package fyaml_test

import (
	"fmt"
	"strings"
)

// testLogger keeps debug and warning lines for tests.
type testLogger struct {
	debug strings.Builder
	warn  strings.Builder
}

func (l *testLogger) Debugf(format string, args ...interface{}) {
	fmt.Fprintf(&l.debug, format+"\n", args...)
}

func (l *testLogger) Warnf(format string, args ...interface{}) {
	fmt.Fprintf(&l.warn, format+"\n", args...)
}

func (l *testLogger) String() string {
	return l.debug.String() + l.warn.String()
}

func (l *testLogger) lines() []string {
	text := strings.TrimSuffix(l.warn.String(), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}
