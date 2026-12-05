//go:build windows

package filedialogs

import "context"

func pickNative(ctx context.Context, mode string, runner CommandRunner, _ EnvLookup) (PickerResult, error) {
	return pickWindows(ctx, mode, runner)
}
