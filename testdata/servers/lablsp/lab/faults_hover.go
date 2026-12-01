package lab

// Hover faults: textDocument/hover results.
var (
	faultHoverByteColumns = register("hover.byte-columns",
		"reports the hover range in UTF-8 bytes whatever position encoding was negotiated")
	faultHoverMissingContents = register("hover.missing-contents",
		"answers hover with a range but without the required contents property")
)
