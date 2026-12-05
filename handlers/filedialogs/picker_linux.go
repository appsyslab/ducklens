//go:build linux

package filedialogs

import "context"

func pickNative(ctx context.Context, mode string, runner CommandRunner, getenv EnvLookup) (PickerResult, error) {
	return pickLinux(ctx, mode, runner, getenv)
}
