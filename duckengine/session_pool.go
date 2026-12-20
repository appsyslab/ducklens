package duckengine

import (
	"container/list"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultSessionIdleTTL    = 10 * time.Minute
	defaultMaxPooledSessions = 32
)

type sessionPoolKey struct {
	userID      int64
	workspaceID int64
}

type pooledSession struct {
	mu          sync.Mutex
	key         sessionPoolKey
	fingerprint string
	gen         uint64

	db       *sql.DB
	conn     *sql.Conn
	warnings []SourceWarning
	release  func()

	lastUsed time.Time
	closed   bool
	lruElem  *list.Element
}

func (s *pooledSession) closeLocked() {
	if s.closed {
		return
	}
	s.closed = true
	if s.conn != nil {
		_ = s.conn.Close()
		s.conn = nil
	}
	if s.db != nil {
		_ = s.db.Close()
		s.db = nil
	}
	if s.release != nil {
		rel := s.release
		s.release = nil
		rel()
	}
}

func (s *pooledSession) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
}

type sessionLease struct {
	conn     *sql.Conn
	warnings []SourceWarning
	tainted  bool
	done     func(tainted bool)
}

func (l *sessionLease) taint() {
	if l != nil {
		l.tainted = true
	}
}

func (l *sessionLease) release() {
	if l != nil && l.done != nil {
		fn := l.done
		l.done = nil
		fn(l.tainted)
	}
}

// SessionPoolStats reports runtime counters for the prepared session pool.
type SessionPoolStats struct {
	ActiveSessions int
	Hits           int64
	Misses         int64
	Evictions      int64
}

type sessionPool struct {
	idleTTL     time.Duration
	maxSessions int

	mu              sync.Mutex
	entries         map[sessionPoolKey]*pooledSession
	lru             *list.List // front = most recently used, back = least recently used
	wsInvalidations map[int64]uint64
	wsMaintenance   map[int64]int
	wsOpening       map[int64]chan struct{}
	closed          bool

	hits      int64
	misses    int64
	evictions int64

	stopCh chan struct{}
	wg     sync.WaitGroup
}

func newSessionPool(idleTTL time.Duration, maxSessions int) *sessionPool {
	if idleTTL <= 0 {
		idleTTL = defaultSessionIdleTTL
	}
	if maxSessions <= 0 {
		maxSessions = defaultMaxPooledSessions
	}
	p := &sessionPool{
		idleTTL:         idleTTL,
		maxSessions:     maxSessions,
		entries:         make(map[sessionPoolKey]*pooledSession),
		lru:             list.New(),
		wsInvalidations: make(map[int64]uint64),
		wsMaintenance:   make(map[int64]int),
		wsOpening:       make(map[int64]chan struct{}),
		stopCh:          make(chan struct{}),
	}

	reaperInterval := idleTTL / 2
	if reaperInterval > time.Minute {
		reaperInterval = time.Minute
	}
	if reaperInterval < 10*time.Millisecond {
		reaperInterval = 10 * time.Millisecond
	}

	p.wg.Add(1)
	go p.reapLoop(reaperInterval)
	return p
}

func (p *sessionPool) reapLoop(interval time.Duration) {
	defer p.wg.Done()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-p.stopCh:
			return
		case now := <-ticker.C:
			p.reapExpired(now)
		}
	}
}

func (p *sessionPool) reapExpired(now time.Time) {
	var expired []*pooledSession
	p.mu.Lock()
	if !p.closed {
		for k, entry := range p.entries {
			if !entry.lastUsed.IsZero() && now.Sub(entry.lastUsed) >= p.idleTTL {
				p.removeLocked(k, entry)
				p.evictions++
				expired = append(expired, entry)
			}
		}
	}
	p.mu.Unlock()

	for _, entry := range expired {
		entry.close()
	}
}

func (p *sessionPool) removeLocked(k sessionPoolKey, entry *pooledSession) {
	if cur, ok := p.entries[k]; ok && cur == entry {
		delete(p.entries, k)
	}
	if entry.lruElem != nil {
		p.lru.Remove(entry.lruElem)
		entry.lruElem = nil
	}
}

func (p *sessionPool) touchLocked(entry *pooledSession, now time.Time) {
	entry.lastUsed = now
	if entry.lruElem != nil {
		p.lru.MoveToFront(entry.lruElem)
	} else {
		entry.lruElem = p.lru.PushFront(entry)
	}
}

func (p *sessionPool) stats() SessionPoolStats {
	p.mu.Lock()
	defer p.mu.Unlock()
	return SessionPoolStats{
		ActiveSessions: len(p.entries),
		Hits:           p.hits,
		Misses:         p.misses,
		Evictions:      p.evictions,
	}
}

func (p *sessionPool) close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	close(p.stopCh)
	toClose := make([]*pooledSession, 0, len(p.entries))
	for k, entry := range p.entries {
		p.removeLocked(k, entry)
		toClose = append(toClose, entry)
	}
	p.mu.Unlock()

	p.wg.Wait()
	for _, entry := range toClose {
		entry.close()
	}
}

// beginWorkspaceMaintenance marks workspaceID as undergoing maintenance
// (Compact/Reset/Delete), increments its invalidation generation, and evicts
// any pooled sessions for workspaceID so their storage locks are released.
func (p *sessionPool) beginWorkspaceMaintenance(workspaceID int64) func() {
	if workspaceID <= 0 {
		return func() {}
	}
	var evicted []*pooledSession
	p.mu.Lock()
	p.wsMaintenance[workspaceID]++
	p.wsInvalidations[workspaceID]++
	for k, entry := range p.entries {
		if k.workspaceID == workspaceID {
			p.removeLocked(k, entry)
			p.evictions++
			evicted = append(evicted, entry)
		}
	}
	p.mu.Unlock()

	for _, entry := range evicted {
		entry.close()
	}

	return func() {
		p.mu.Lock()
		if p.wsMaintenance[workspaceID] <= 1 {
			delete(p.wsMaintenance, workspaceID)
		} else {
			p.wsMaintenance[workspaceID]--
		}
		p.mu.Unlock()
	}
}

// invalidateWorkspace evicts all pooled sessions for workspaceID and bumps its
// invalidation generation so in-flight sessions are closed rather than retained.
func (p *sessionPool) invalidateWorkspace(workspaceID int64) {
	if workspaceID <= 0 {
		return
	}
	var evicted []*pooledSession
	p.mu.Lock()
	p.wsInvalidations[workspaceID]++
	for k, entry := range p.entries {
		if k.workspaceID == workspaceID {
			p.removeLocked(k, entry)
			p.evictions++
			evicted = append(evicted, entry)
		}
	}
	p.mu.Unlock()

	for _, entry := range evicted {
		entry.close()
	}
}

// acquire returns a locked sessionLease for (sc.UserID, sc.WorkspaceID) with
// matching fingerprint, rebuilding on miss, expiry, or fingerprint mismatch.
func (p *sessionPool) acquire(ctx context.Context, e *Engine, sc SessionContext, opts sessionOpenOptions, fingerprint string) (*sessionLease, error) {
	key := sessionPoolKey{
		userID:      sc.UserID,
		workspaceID: sc.WorkspaceID,
	}

	for {
		now := time.Now()
		var (
			existing    *pooledSession
			staleToKill []*pooledSession
			waitCh      chan struct{}
			openCh      chan struct{}
			canPool     bool
			gen         uint64
		)

		p.mu.Lock()
		if p.closed || p.wsMaintenance[sc.WorkspaceID] > 0 {
			canPool = false
		} else {
			canPool = true
			gen = p.wsInvalidations[sc.WorkspaceID]
			if ch, busy := p.wsOpening[sc.WorkspaceID]; busy {
				waitCh = ch
			} else if cur, ok := p.entries[key]; ok {
				if !cur.lastUsed.IsZero() && now.Sub(cur.lastUsed) >= p.idleTTL {
					p.removeLocked(key, cur)
					p.evictions++
					staleToKill = append(staleToKill, cur)
				} else if cur.fingerprint != fingerprint {
					p.removeLocked(key, cur)
					p.evictions++
					staleToKill = append(staleToKill, cur)
				} else {
					existing = cur
				}
			}

			if waitCh == nil && existing == nil {
				for k, other := range p.entries {
					if k.workspaceID == sc.WorkspaceID {
						p.removeLocked(k, other)
						p.evictions++
						staleToKill = append(staleToKill, other)
					}
				}
				openCh = make(chan struct{})
				p.wsOpening[sc.WorkspaceID] = openCh
			}
		}
		p.mu.Unlock()

		if waitCh != nil {
			select {
			case <-waitCh:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		for _, s := range staleToKill {
			s.close()
		}

		if !canPool {
			return e.openEphemeralSession(ctx, sc, opts)
		}

		if existing != nil {
			existing.mu.Lock()
			if existing.closed || existing.fingerprint != fingerprint {
				existing.closeLocked()
				existing.mu.Unlock()
				p.mu.Lock()
				p.removeLocked(key, existing)
				p.mu.Unlock()
				continue
			}

			p.mu.Lock()
			expired := !existing.lastUsed.IsZero() && time.Since(existing.lastUsed) >= p.idleTTL
			staleGen := expired || p.closed || p.wsMaintenance[sc.WorkspaceID] > 0 || p.wsInvalidations[sc.WorkspaceID] != existing.gen
			if staleGen {
				p.removeLocked(key, existing)
				if expired {
					p.evictions++
				}
			} else {
				p.hits++
				p.touchLocked(existing, time.Now())
			}
			p.mu.Unlock()

			if staleGen {
				existing.closeLocked()
				existing.mu.Unlock()
				continue
			}

			return p.newLease(ctx, existing), nil
		}

		// Serialize cold opens per workspace via wsOpening so we never hold
		// pooledSession.mu while waiting on LocalStorageBackend.wsLocks, and
		// never race against another goroutine holding an idle session for the
		// same workspaceID.
		db, conn, warnings, rel, err := e.buildRawSession(ctx, sc, opts)
		if err != nil {
			p.mu.Lock()
			delete(p.wsOpening, sc.WorkspaceID)
			close(openCh)
			p.mu.Unlock()
			return nil, err
		}

		entry := &pooledSession{
			key:         key,
			fingerprint: fingerprint,
			gen:         gen,
			db:          db,
			conn:        conn,
			warnings:    warnings,
			release:     rel,
		}
		entry.mu.Lock()

		p.mu.Lock()
		delete(p.wsOpening, sc.WorkspaceID)
		close(openCh)
		if p.closed || p.wsMaintenance[sc.WorkspaceID] > 0 || p.wsInvalidations[sc.WorkspaceID] != gen {
			p.mu.Unlock()
			entry.closeLocked()
			entry.mu.Unlock()
			return e.openEphemeralSession(ctx, sc, opts)
		}
		p.entries[key] = entry
		p.touchLocked(entry, time.Now())
		p.misses++
		p.mu.Unlock()

		return p.newLease(ctx, entry), nil
	}
}

func (p *sessionPool) newLease(ctx context.Context, entry *pooledSession) *sessionLease {
	warningsCopy := make([]SourceWarning, len(entry.warnings))
	copy(warningsCopy, entry.warnings)

	return &sessionLease{
		conn:     entry.conn,
		warnings: warningsCopy,
		done: func(tainted bool) {
			var victims []*pooledSession
			shouldClose := tainted || ctx.Err() != nil

			p.mu.Lock()
			if !shouldClose {
				if p.closed || p.wsMaintenance[entry.key.workspaceID] > 0 || p.wsInvalidations[entry.key.workspaceID] != entry.gen {
					shouldClose = true
				} else if cur, ok := p.entries[entry.key]; !ok || cur != entry {
					shouldClose = true
				}
			}

			if shouldClose {
				if cur, ok := p.entries[entry.key]; ok && cur == entry {
					p.removeLocked(entry.key, entry)
					p.evictions++
				}
			} else {
				p.touchLocked(entry, time.Now())
				for len(p.entries) > p.maxSessions {
					back := p.lru.Back()
					if back == nil {
						break
					}
					victim := back.Value.(*pooledSession)
					if victim == entry {
						break
					}
					p.removeLocked(victim.key, victim)
					p.evictions++
					victims = append(victims, victim)
				}
			}
			p.mu.Unlock()

			if shouldClose {
				entry.closeLocked()
			}
			entry.mu.Unlock()

			for _, v := range victims {
				v.close()
			}
		},
	}
}

// sessionFingerprint computes a deterministic SHA-256 hash over engine
// settings and canonically sorted SessionContext fields.
func (e *Engine) sessionFingerprint(sc SessionContext, strictUC bool) string {
	h := sha256.New()
	writeKV := func(k, v string) {
		_, _ = fmt.Fprintf(h, "%s=%d:%s\n", k, len(v), v)
	}

	writeKV("storage.mode", e.StorageMode())
	if e.Storage != nil {
		if stats, err := e.Storage.Stats(sc.WorkspaceID); err == nil {
			writeKV("storage.location", stats.Location)
		}
		if local, ok := e.Storage.(*LocalStorageBackend); ok {
			writeKV("storage.data_dir", local.dataDir)
		}
		if provider, ok := e.Storage.(SandboxPolicyProvider); ok {
			pol := provider.SandboxPolicy()
			writeKV("storage.needs_external", strconv.FormatBool(pol.NeedsExternalAccess))
			dirs := append([]string(nil), pol.AllowedDirs...)
			sort.Strings(dirs)
			for _, d := range dirs {
				writeKV("storage.allowed_dir", d)
			}
		}
	}

	writeKV("engine.memory_limit", e.MemoryLimit)
	writeKV("engine.temp_dir", e.TempDir)
	writeKV("engine.max_temp_dir_size", e.MaxTempDirSize)
	writeKV("engine.sandbox", strconv.FormatBool(e.SandboxEnabled))

	allowedDirs := append([]string(nil), e.AllowedDirs...)
	sort.Strings(allowedDirs)
	for _, d := range allowedDirs {
		writeKV("engine.allowed_dir", d)
	}

	writeKV("sc.workspace_id", strconv.FormatInt(sc.WorkspaceID, 10))
	writeKV("sc.strict_uc", strconv.FormatBool(strictUC))

	sources := append([]SourceSpec(nil), sc.Sources...)
	sort.Slice(sources, func(i, j int) bool {
		if sources[i].Name != sources[j].Name {
			return sources[i].Name < sources[j].Name
		}
		if sources[i].Path != sources[j].Path {
			return sources[i].Path < sources[j].Path
		}
		if sources[i].SourceType != sources[j].SourceType {
			return sources[i].SourceType < sources[j].SourceType
		}
		return sources[i].Format < sources[j].Format
	})
	for _, src := range sources {
		writeKV("src.name", src.Name)
		writeKV("src.path", src.Path)
		writeKV("src.type", src.SourceType)
		writeKV("src.format", src.Format)
		writeKV("src.opt.delim", src.Options.Delimiter)
		writeKV("src.opt.header", formatOptionalBool(src.Options.Header))
		writeKV("src.opt.ignore_errors", strconv.FormatBool(src.Options.IgnoreErrors))
		writeKV("src.opt.hive", strconv.FormatBool(src.Options.HivePartitioning))
		writeKV("src.opt.union_by_name", strconv.FormatBool(src.Options.UnionByName))
		writeKV("src.opt.json_format", strings.ToLower(strings.TrimSpace(src.Options.JSONFormat)))
		writeKV("src.opt.max_obj_size", strconv.FormatInt(src.Options.MaximumObjectSize, 10))
		writeKV("src.opt.sheet", src.Options.Sheet)
		writeKV("src.opt.all_varchar", strconv.FormatBool(src.Options.AllVarchar))
		writeKV("src.opt.read_only", formatOptionalBool(src.Options.ReadOnly))
	}

	secrets := append([]S3SecretSpec(nil), sc.Secrets...)
	sort.Slice(secrets, func(i, j int) bool {
		if secrets[i].Name != secrets[j].Name {
			return secrets[i].Name < secrets[j].Name
		}
		if secrets[i].Endpoint != secrets[j].Endpoint {
			return secrets[i].Endpoint < secrets[j].Endpoint
		}
		return secrets[i].AccessKeyID < secrets[j].AccessKeyID
	})
	for _, sec := range secrets {
		writeKV("sec.name", sec.Name)
		writeKV("sec.auth_type", sec.AuthType)
		writeKV("sec.region", sec.Region)
		writeKV("sec.endpoint", sec.Endpoint)
		writeKV("sec.url_style", sec.URLStyle)
		writeKV("sec.aws_profile", sec.AWSProfile)
		writeKV("sec.access_key", sec.AccessKeyID)
		writeKV("sec.secret_key", sec.SecretAccessKey)
		writeKV("sec.session_token", sec.SessionToken)
	}

	ucs := append([]UCSpec(nil), sc.UCConnections...)
	sort.Slice(ucs, func(i, j int) bool {
		if ucs[i].Name != ucs[j].Name {
			return ucs[i].Name < ucs[j].Name
		}
		if ucs[i].Endpoint != ucs[j].Endpoint {
			return ucs[i].Endpoint < ucs[j].Endpoint
		}
		return ucs[i].CatalogName < ucs[j].CatalogName
	})
	for _, uc := range ucs {
		writeKV("uc.name", uc.Name)
		writeKV("uc.endpoint", uc.Endpoint)
		writeKV("uc.catalog", uc.CatalogName)
		writeKV("uc.default_schema", uc.DefaultSchema)
		writeKV("uc.aws_region", uc.AWSRegion)
		writeKV("uc.token", uc.Token)
	}

	return hex.EncodeToString(h.Sum(nil))
}

func formatOptionalBool(b *bool) string {
	if b == nil {
		return "nil"
	}
	return strconv.FormatBool(*b)
}
