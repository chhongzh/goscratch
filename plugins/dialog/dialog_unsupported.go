//go:build !(windows || (((darwin && !ios) || (linux && !android)) && cgo))

package dialog

import (
	"context"
	"errors"

	rt "github.com/chhongzh/goscratch/runtime"
)

var errUnsupported = errors.New("dialog: requires a Windows desktop build or a macOS/Linux desktop build with CGO")

func Info(context.Context, *rt.Thread, rt.Value, rt.Value) error {
	return errUnsupported
}

func Error(context.Context, *rt.Thread, rt.Value, rt.Value) error {
	return errUnsupported
}

func Confirm(context.Context, *rt.Thread, rt.Value, rt.Value) (bool, error) {
	return false, errUnsupported
}

func OpenFile(context.Context, *rt.Thread) (rt.Value, error) {
	return rt.Str(""), errUnsupported
}

func SaveFile(context.Context, *rt.Thread) (rt.Value, error) {
	return rt.Str(""), errUnsupported
}

func ChooseFolder(context.Context, *rt.Thread) (rt.Value, error) {
	return rt.Str(""), errUnsupported
}
