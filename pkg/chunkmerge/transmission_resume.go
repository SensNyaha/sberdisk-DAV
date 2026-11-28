package chunkmerge

// TransmissionResumeBlockBytes is the data unit used by Transmission 4.x
// resume progress.blocks, independently of torrent piece length.
const TransmissionResumeBlockBytes int64 = 16 << 10

// ParseTransmission4ResumeBlocks reads received-block claims, not the
// progress.pieces bitmap (which records checks, including missing pieces).
// Claims still require an independent content audit before they are trusted.
// Short raw bitmaps omit false trailing bits, matching Transmission 4.0.5.
func ParseTransmission4ResumeBlocks(data []byte, totalBytes int64) ([]bool, error) {
	if len(data) == 0 || len(data) > 1<<20 || totalBytes <= 0 || totalBytes > TransmissionResumeBlockBytes*(1<<20) {
		return nil, ErrInvalid
	}
	p := torrentParser{data: data}
	root, err := p.parse(0)
	if err != nil || p.offset != len(data) || root.kind != 'd' {
		return nil, ErrInvalid
	}
	progress := root.dict["progress"]
	if progress.kind != 'd' {
		return nil, ErrInvalid
	}
	blocks, ok := progress.dict["blocks"]
	if !ok {
		if have := progress.dict["have"]; have.kind == 's' && string(have.str) == "all" {
			blocks = have
		} else {
			return nil, ErrInvalid
		}
	}
	if blocks.kind != 's' {
		return nil, ErrInvalid
	}
	count := int((totalBytes + TransmissionResumeBlockBytes - 1) / TransmissionResumeBlockBytes)
	result := make([]bool, count)
	switch string(blocks.str) {
	case "all":
		for i := range result {
			result[i] = true
		}
	case "none", "":
	default:
		if len(blocks.str) > (count+7)/8 {
			return nil, ErrInvalid
		}
		if count%8 != 0 && len(blocks.str) == (count+7)/8 && blocks.str[len(blocks.str)-1]&byte((1<<(8-count%8))-1) != 0 {
			return nil, ErrInvalid
		}
		for i := range result {
			result[i] = i/8 < len(blocks.str) && blocks.str[i/8]&(128>>uint(i%8)) != 0
		}
	}
	return result, nil
}
