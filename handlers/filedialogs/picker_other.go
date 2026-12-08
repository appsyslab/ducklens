//go:build !darwin && !linux && !windows

package filedialogs

import "context"

func pickNative(_ context.Context, _ string, _ CommandRunner, _ EnvLookup) (PickerResult, error) {
	return pickUnsupported()
}
