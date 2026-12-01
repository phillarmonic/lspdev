package lab

// Lifecycle faults: the initialize, shutdown, and exit sequence.
var (
	faultAnswerBeforeInitialize = register("lifecycle.answer-before-initialize",
		"answers requests that arrive before initialize instead of failing them with ServerNotInitialized (-32002)")
	faultExitZeroWithoutShutdown = register("lifecycle.exit-zero-without-shutdown",
		"exits with code 0 on exit even when no shutdown request came first")
	faultMalformedInitializeResult = register("lifecycle.malformed-initialize-result",
		"answers initialize with a capabilities member that is a string, not an object")
	faultNotifyDuringInitialize = register("lifecycle.notify-during-initialize",
		"sends textDocument/publishDiagnostics before it answers initialize")
	faultAnswerAfterShutdown = register("lifecycle.answer-after-shutdown",
		"answers requests that arrive after shutdown instead of failing them with InvalidRequest (-32600)")
)
