import { useCallback, useEffect, useState } from 'react';
import { apiFetch } from '../../lib/csrf';
import type {
  AIChartSpec,
  AIChatMessage,
  AIChatResponse,
  AIConfig,
  AIToolCallRecord,
} from '../../types';

export interface AiTurn {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  toolCalls?: AIToolCallRecord[];
  suggestedSql?: string;
  chart?: AIChartSpec | null;
  explanation?: string;
}

const CONFIG_STORAGE_KEY = 'ducklens.ai.config';

export const AI_PROVIDER_DEFAULTS: Record<AIConfig['provider'], { base_url: string; model: string }> = {
  ollama: { base_url: 'http://127.0.0.1:11434/v1', model: 'llama3.1' },
  llamacpp: { base_url: 'http://127.0.0.1:8080/v1', model: 'local-model' },
  byok: { base_url: 'https://api.openai.com/v1', model: 'gpt-4o-mini' },
};

export function loadStoredAiConfig(): AIConfig {
  try {
    const raw = window.localStorage.getItem(CONFIG_STORAGE_KEY);
    if (raw) {
      const parsed = JSON.parse(raw) as Partial<AIConfig>;
      const provider: AIConfig['provider'] =
        parsed.provider === 'llamacpp' || parsed.provider === 'byok' ? parsed.provider : 'ollama';
      return {
        provider,
        base_url: parsed.base_url || AI_PROVIDER_DEFAULTS[provider].base_url,
        model: parsed.model || AI_PROVIDER_DEFAULTS[provider].model,
        api_key: '',
        allow_row_data: Boolean(parsed.allow_row_data),
      };
    }
  } catch {
    // Ignore storage errors and use safe defaults.
  }
  return {
    provider: 'ollama',
    base_url: AI_PROVIDER_DEFAULTS.ollama.base_url,
    model: AI_PROVIDER_DEFAULTS.ollama.model,
    api_key: '',
    allow_row_data: false,
  };
}

export interface UseAiAnalystOptions {
  workspaceId: number;
  getActiveSql?: () => string;
  getLastError?: () => string | null;
}

export function useAiAnalyst({ workspaceId, getActiveSql, getLastError }: UseAiAnalystOptions) {
  const [config, setConfigState] = useState<AIConfig>(() => loadStoredAiConfig());
  const [turns, setTurns] = useState<AiTurn[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [activeChart, setActiveChart] = useState<AIChartSpec | null>(null);

  useEffect(() => {
    setTurns([]);
    setError(null);
    setActiveChart(null);
  }, [workspaceId]);

  const setConfig = useCallback((next: Partial<AIConfig>) => {
    setConfigState((prev) => {
      const merged: AIConfig = { ...prev, ...next };
      if (next.provider && next.provider !== prev.provider) {
        merged.base_url = next.base_url ?? AI_PROVIDER_DEFAULTS[next.provider].base_url;
        merged.model = next.model ?? AI_PROVIDER_DEFAULTS[next.provider].model;
      }
      try {
        // Never persist API keys to localStorage.
        window.localStorage.setItem(
          CONFIG_STORAGE_KEY,
          JSON.stringify({
            provider: merged.provider,
            base_url: merged.base_url,
            model: merged.model,
            allow_row_data: merged.allow_row_data,
          }),
        );
      } catch {
        // Ignore storage errors.
      }
      return merged;
    });
  }, []);

  const sendMessage = useCallback(
    async (text: string) => {
      const trimmed = text.trim();
      if (!trimmed || loading) return;

      const userTurn: AiTurn = {
        id: `u-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        role: 'user',
        content: trimmed,
      };
      const messages: AIChatMessage[] = [...turns, userTurn].map((t) => ({
        role: t.role,
        content: t.content,
      }));

      setTurns((prev) => [...prev, userTurn]);
      setLoading(true);
      setError(null);

      try {
        const { ok, data } = await apiFetch<AIChatResponse & { error?: string }>(
          `/workspaces/${workspaceId}/ai/chat`,
          {
            method: 'POST',
            body: JSON.stringify({
              config,
              messages,
              active_sql: getActiveSql?.() ?? '',
              last_error: getLastError?.() ?? '',
            }),
          },
        );
        if (!ok) {
          setError(data?.error || 'AI request failed.');
          return;
        }
        const assistantTurn: AiTurn = {
          id: `a-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
          role: 'assistant',
          content: data.reply || '',
          toolCalls: data.tool_calls,
          suggestedSql: data.suggested_sql,
          chart: data.chart ?? null,
          explanation: data.explanation,
        };
        if (data.chart) {
          setActiveChart(data.chart);
        }
        setTurns((prev) => [...prev, assistantTurn]);
      } catch (err) {
        setError(err instanceof Error ? err.message : 'AI request failed.');
      } finally {
        setLoading(false);
      }
    },
    [workspaceId, config, turns, loading, getActiveSql, getLastError],
  );

  const fixSQL = useCallback(
    async (sql: string, errorMessage: string) => {
      const trimmedSql = sql.trim();
      const trimmedErr = errorMessage.trim();
      if (!trimmedSql || !trimmedErr || loading) return;

      const userTurn: AiTurn = {
        id: `u-fix-${Date.now()}`,
        role: 'user',
        content: `Fix this SQL error:\n${trimmedErr}`,
      };
      setTurns((prev) => [...prev, userTurn]);
      setLoading(true);
      setError(null);

      try {
        const { ok, data } = await apiFetch<AIChatResponse & { error?: string }>(
          `/workspaces/${workspaceId}/ai/fix-sql`,
          {
            method: 'POST',
            body: JSON.stringify({
              config,
              sql: trimmedSql,
              error_message: trimmedErr,
            }),
          },
        );
        if (!ok) {
          setError(data?.error || 'Fix with AI failed.');
          return;
        }
        setTurns((prev) => [
          ...prev,
          {
            id: `a-fix-${Date.now()}`,
            role: 'assistant',
            content: data.explanation || data.reply || 'Here is a suggested fix:',
            suggestedSql: data.suggested_sql,
            explanation: data.explanation,
          },
        ]);
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Fix with AI failed.');
      } finally {
        setLoading(false);
      }
    },
    [workspaceId, config, loading],
  );

  const clearChat = useCallback(() => {
    setTurns([]);
    setError(null);
    setActiveChart(null);
  }, []);

  return {
    config,
    setConfig,
    turns,
    loading,
    error,
    activeChart,
    setActiveChart,
    sendMessage,
    fixSQL,
    clearChat,
  };
}

export type AiAnalystController = ReturnType<typeof useAiAnalyst>;
