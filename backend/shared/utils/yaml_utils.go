package utils

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

func StringToObjectYAML[T any](input string) (obj T, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			var zero T
			obj = zero
			err = fmt.Errorf("panic in StringToObjectYAML: %v", recovered)
		}
	}()
	err = yaml.Unmarshal([]byte(input), &obj)
	return obj, err
}

func ObjectToStringYAML[T any](obj T) (str string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			str = ""
			err = fmt.Errorf("panic in ObjectToStringYAML: %v", recovered)
		}
	}()
	bytes, err := yaml.Marshal(obj)
	return string(bytes), err
}

func StringToObjectYAMLStrict[T any](input string) (obj T, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			var zero T
			obj = zero
			err = fmt.Errorf("panic in StringToObjectYAMLStrict: %v", recovered)
		}
	}()
	decoder := yaml.NewDecoder(strings.NewReader(input))
	decoder.KnownFields(true)
	err = decoder.Decode(&obj)
	if errors.Is(err, io.EOF) {
		return obj, nil
	}
	return obj, err
}
