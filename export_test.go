package workflows

// AllCodes lists every Code, so that the tests can check that each one has a test.
var AllCodes = []Code{
	CodeNoMain, CodeEmptyName, CodeDuplicateStep, CodeReservedStepName, CodeDuplicateParam, CodeInvalidDefault, CodeSubworkflowConflict,
	CodeUnknownJump, CodeJumpAcrossBoundary, CodeBreakOutsideFor, CodeNextNotAllowed,
	CodeNoBody, CodeUnknownBody, CodeUnboundVar, CodeInvalidValue, CodeInvalidStr,
	CodeInvalidTarget, CodeKindMismatch, CodeAssignCount, CodeSwitchCount, CodeConditionBody,
	CodeExprTooLong, CodeTryDirectFor, CodeTryBody, CodeRetryPolicy, CodeParallelBody,
	CodeParallelBranchCount, CodeParallelDepth, CodeParallelReturn, CodeParallelNotShared,
	CodeSubworkflowArgs, CodeRawCallName, CodeUnsupportedCallKind, CodeCallArgs, CodeUnknownField, CodeBlockingInExpr,
}
