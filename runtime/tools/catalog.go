package tools

import (
	domrt "mosaic/domain/runtime"
)

// BuiltinCatalog returns Specs for process-builtin tools (no run-scoped deps required).
// Used by GET /api/v1/tools for Agent policy pickers. MCP tools are not included here;
// they appear only when a ToolProvider is configured for a run.
func BuiltinCatalog() []domrt.ToolSpec {
	return []domrt.ToolSpec{
		(ProjectDocumentsSearchTool{}).Spec(),
		(ProjectDocumentsReadTool{}).Spec(),
		(ProjectFileReadTool{}).Spec(),
		(HTTPGetTool{}).Spec(),
		(SandboxTestRunTool{}).Spec(),
		(MarkdownArtifactCreateTool{}).Spec(),
	}
}
