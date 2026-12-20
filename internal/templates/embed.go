package templates

import _ "embed"

//go:embed files/lakefile.toml
var LakefileTOML string

//go:embed files/Prelude.lean
var PreludeLean string

//go:embed files/DomainCore.lean
var DomainCoreLean string

//go:embed files/accord-plan.formula.toml
var FormulaTOML string

//go:embed files/hook_on_change.sh
var HookOnChangeSH string

//go:embed files/pre_push.sh
var PrePushSH string

//go:embed files/accord.yml
var CIWorkflowYML string

//go:embed files/AGENTS.accord.md
var AgentsAccordMD string
