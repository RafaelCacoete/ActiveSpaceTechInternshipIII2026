package packet

// CRC-16 exactly as lib/CRC/CRC.cpp in the firmware: polynomial 0xD175,
// init 0, xorout 0, no reflection, MSB-first over the bytes as they sit on the
// wire.
//
// This is NOT CRC-16/CCITT-FALSE. The previous generation of this protocol used
// polynomial 0x1021 with a 0xFFFF seed, and the two are not compatible in
// either direction: a frame checksummed the old way is dropped by every board,
// and one checksummed this way was dropped by the old ARX. There is deliberately
// no compatibility mode.
const CRCPoly uint16 = 0xD175

var crcTable = buildCRCTable()

func buildCRCTable() [256]uint16 {
	var t [256]uint16

	for i := range t {
		c := uint16(i) << 8
		for range 8 {
			if c&0x8000 != 0 {
				c = (c << 1) ^ CRCPoly
			} else {
				c <<= 1
			}
		}
		t[i] = c
	}

	return t
}

// CRC over a contiguous run of frame bytes.
//
// Takes a slice rather than accumulating field by field because that is how the
// firmware uses it: the header CRC covers the six header bytes, and the packet
// CRC covers everything before itself -- the sync byte and the header CRC
// included. Anything that tried to checksum "the fields" would get the second
// one wrong.
func CRC(data []byte) uint16 {
	var crc uint16

	for _, b := range data {
		crc = crcTable[byte(crc>>8)^b] ^ (crc << 8)
	}

	return crc
}
