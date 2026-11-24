package application

import (
	"github.com/kipitix/growscada/internal/server/domain/version"
)

// clientVersion parses the Version a client states; a negative one is no
// version at all: the client's input, not a conflict.
func clientVersion[T any](raw int) (version.Version[T], error) {
	expected, err := version.New(version.WithNumber[T](raw))
	if err != nil {
		return expected, invalidInputField("version", err)
	}
	return expected, nil
}
