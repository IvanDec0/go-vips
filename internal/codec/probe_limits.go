package codec

// Bounds used by the header metadata parsers. They cap untrusted counts,
// chains and decompressed payloads so malformed inputs cannot force unbounded
// work or allocations.
const (
	maxProbeSegments      = 4096
	maxGIFBlocks          = 4096
	maxProbeIFDEntries    = 2048
	maxMetadataBlock      = 4 << 20
	maxXMPBytes           = 1 << 20
	maxTextBytes          = 256 << 10
	maxIPTCBytes          = 1 << 20
	maxIPTCFieldBytes     = 64 << 10
	maxIPTCDataSets       = 4096
	maxIPTCKeywords       = 128
	maxICCBytes           = 4 << 20
	maxICCTagCount        = 256
	maxICCSegments        = 256
	maxCommentBytes       = 64 << 10
	maxComments           = 64
	maxTextEntries        = 256
	maxPhotoshopResources = 256
	maxEXIFStringBytes    = 64 << 10
	maxReportDimension    = 1 << 30
)
