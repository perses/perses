module: "github.com/perses/perses/testdata/disjunct@v0"
// The panel schema embeds a disjunction of definitions next to the field `c`. From language version v0.18.0,
// strict embedding closes `spec` to the fields of the definitions, which would reject `c`.
language: {
	version: "v0.17.1"
}
