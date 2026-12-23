module: "github.com/perses/perses/cue@v0"
language: {
	version: "v0.18.0"
}
source: {
	kind: "git"
}
deps: {
	"github.com/perses/shared/cue@v0": {
		v:       "v0.56.0-beta.6"
		default: true
	}
	"github.com/perses/spec/cue@v0": {
		v:       "v0.4.0-beta.2"
		default: true
	}
}
