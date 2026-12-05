package utils

import (
	"fmt"

	sonic "github.com/bytedance/sonic"
)

var (
	fastestConfigSonic = sonic.ConfigFastest
)

func StringToObjectJSON[T any](str string) (obj T, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			var zero T
			obj = zero
			err = fmt.Errorf("panic in StringToObjectJSON: %v", recovered)
		}
	}()
	err = fastestConfigSonic.UnmarshalFromString(str, &obj)
	return obj, err
}

func ObjectToStringJSON[T any](obj T) (str string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			str = ""
			err = fmt.Errorf("panic in ObjectToStringJSON: %v", recovered)
		}
	}()
	str, err = fastestConfigSonic.MarshalToString(obj)
	return str, err
}
