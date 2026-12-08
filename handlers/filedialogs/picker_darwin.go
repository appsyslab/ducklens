//go:build darwin

package filedialogs

import "context"

func pickNative(ctx context.Context, mode string, runner CommandRunner, _ EnvLookup) (PickerResult, error) {
	return pickDarwin(ctx, mode, runner)
}
