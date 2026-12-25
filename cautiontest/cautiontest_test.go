package cautiontest_test

import (
	"testing"

	"github.com/nullentropy/caution"
	"github.com/nullentropy/caution/cautiontest"
)

func TestWindow(t *testing.T) {
	w := cautiontest.Open(t, func(s *caution.Session) caution.Node {
		name := caution.TextField("").Placeholder("Name")
		greeting := caution.Label("")
		s.OnShortcut("cmd+k", func() { greeting.SetText("") })
		return caution.VStack().Kids(
			name,
			caution.Button("Greet").OnClick(func() { greeting.SetText("Hello, " + name.Value()) }),
			greeting,
		)
	}, cautiontest.Options{})
	w.Click("Name")
	w.Type("Ada")
	w.Click("Greet")
	w.Shows("Hello, Ada")
	w.Key("cmd+k")
	w.Gone("Hello, Ada")
}
