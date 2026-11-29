package publicationpack

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

type zipEntry struct {
	file       *zip.File
	path       string
	components []string
	directory  bool
	record     zipRecord
}

type zipRecord struct{ start, payload, end int }

func openArchive(namespace string, data []byte) ([]zipEntry, error) {
	view, central, err := zipDiscoveryView(data)
	if err != nil {
		return nil, err
	}
	reader, err := zip.NewReader(bytes.NewReader(view), int64(len(view)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, invalid("", "invalid ZIP archive")
	}
	entries := make([]zipEntry, 0, len(reader.File))
	position := central
	for _, file := range reader.File {
		path, err := authoredPath(file)
		if err != nil {
			return nil, err
		}
		if strings.ContainsRune(path, '\\') || strings.ContainsFunc(path, unicode.IsControl) {
			return nil, invalid(path, "ambiguous separator or control character")
		}
		directory := strings.HasSuffix(path, "/")
		components := strings.Split(strings.TrimSuffix(path, "/"), "/")
		for _, component := range components {
			if component == "" || component == "." || component == ".." {
				return nil, invalid(path, "ambiguous path component %q", component)
			}
		}
		if components[0] != namespace || (len(components) == 1 && !directory) {
			return nil, invalid(path, "expected a single top-level directory %q", namespace)
		}
		if !supportedEntry(file, directory) {
			return nil, invalid(path, "unsupported ZIP entry type, compression or flags")
		}
		size, record, err := localRecord(data, central, position, file, path)
		if err != nil {
			return nil, err
		}
		position += size
		entries = append(entries, zipEntry{file, path, components, directory, record})
	}
	if err := checkEntryCollisions(entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func authoredPath(file *zip.File) (string, error) {
	if file.Flags&0x800 != 0 {
		if !utf8.ValidString(file.Name) {
			return "", invalid(file.Name, "invalid UTF-8 ZIP entry name")
		}
		return file.Name, nil
	}
	name, err := charmap.CodePage437.NewDecoder().String(file.Name)
	if err != nil {
		return "", invalid(file.Name, "invalid ZIP entry name")
	}
	return name, nil
}

func supportedEntry(file *zip.File, directory bool) bool {
	const unixTypeMask = 0170000
	const dosVolumeLabel = 0x08
	const dosDirectory = 0x10

	// Deflate tuning, descriptors and UTF-8 are the flags used by the
	// supported unencrypted methods.
	flags := uint16(0x808)
	if file.Method == zip.Deflate {
		flags |= 0x6
	} else if file.Method != zip.Store {
		return false
	}
	if file.Flags&^flags != 0 || file.ExternalAttrs&dosVolumeLabel != 0 {
		return false
	}
	unixType := file.ExternalAttrs >> 16 & unixTypeMask
	if directory {
		return (unixType == 0 || unixType == 0040000) && file.UncompressedSize64 == 0
	}
	return (unixType == 0 || unixType == 0100000) && file.ExternalAttrs&dosDirectory == 0
}

func localRecord(data []byte, centralStart, position int, file *zip.File, path string) (int, zipRecord, error) {
	little := binary.LittleEndian
	if len(data)-position < zipCentralSize {
		return 0, zipRecord{}, invalid(path, "inconsistent ZIP central entry")
	}
	header := data[position:]
	nameLength := int(little.Uint16(header[28:]))
	extraLength := int(little.Uint16(header[30:]))
	size := zipCentralSize + nameLength + extraLength + int(little.Uint16(header[32:]))
	if size > len(header) {
		return 0, zipRecord{}, invalid(path, "inconsistent ZIP central entry")
	}
	extra := header[zipCentralSize+nameLength : zipCentralSize+nameLength+extraLength]
	if string(header[zipCentralSize:zipCentralSize+nameLength]) != file.Name {
		return 0, zipRecord{}, invalid(path, "inconsistent ZIP central entry")
	}
	compressed := little.Uint32(header[20:])
	uncompressed := little.Uint32(header[24:])
	offset := little.Uint32(header[42:])
	disk := little.Uint16(header[34:])
	localOffset, localDisk, ok := localOffsetAndDisk(extra, compressed, uncompressed, offset, disk)
	if !ok || localDisk != 0 || centralStart < 30 || localOffset > uint64(centralStart-30) {
		return 0, zipRecord{}, invalid(path, "invalid ZIP local header offset")
	}
	start := int(localOffset)
	local := data[start:centralStart]
	nameEnd := 30 + int(little.Uint16(local[26:]))
	payload := nameEnd + int(little.Uint16(local[28:]))
	if string(local[:4]) != "PK\x03\x04" || payload > len(local) || file.CompressedSize64 > uint64(len(local)-payload) {
		return 0, zipRecord{}, invalid(path, "invalid ZIP local entry bounds")
	}
	if string(local[30:nameEnd]) != file.Name || little.Uint16(local[6:]) != file.Flags || little.Uint16(local[8:]) != file.Method {
		return 0, zipRecord{}, invalid(path, "ZIP local name, flags or method differ from the central entry")
	}
	dataOffset, offsetErr := file.DataOffset()
	if offsetErr != nil || dataOffset != int64(start+payload) {
		return 0, zipRecord{}, invalid(path, "inconsistent ZIP data offset")
	}
	record := zipRecord{start: start, payload: int(dataOffset), end: int(dataOffset) + int(file.CompressedSize64)}
	if file.Flags&8 != 0 {
		wide := compressed == 0xffffffff || uncompressed == 0xffffffff ||
			little.Uint32(local[18:]) == 0xffffffff || little.Uint32(local[22:]) == 0xffffffff
		n := descriptorLength(data[record.end:centralStart], file, wide)
		if n == 0 {
			return 0, zipRecord{}, invalid(path, "invalid ZIP data descriptor")
		}
		record.end += n
	} else if !matchesLocalSize(local, nameEnd, payload, file) {
		return 0, zipRecord{}, invalid(path, "ZIP local sizes or CRC differ from the central entry")
	}
	return size, record, nil
}

func localOffsetAndDisk(extra []byte, compressed, uncompressed, offset32 uint32, disk16 uint16) (uint64, uint32, bool) {
	offset, disk := uint64(offset32), uint32(disk16)
	if offset32 != 0xffffffff && disk16 != 0xffff {
		return offset, disk, true
	}
	wide := zip64Extra(extra)
	for _, size := range []uint32{uncompressed, compressed} {
		if size == 0xffffffff {
			if len(wide) < 8 {
				return 0, 0, false
			}
			wide = wide[8:]
		}
	}
	if offset32 == 0xffffffff {
		if len(wide) < 8 {
			return 0, 0, false
		}
		offset, wide = binary.LittleEndian.Uint64(wide), wide[8:]
	}
	if disk16 == 0xffff {
		if len(wide) < 4 {
			return 0, 0, false
		}
		disk = binary.LittleEndian.Uint32(wide)
	}
	return offset, disk, true
}

func zip64Extra(extra []byte) []byte {
	for len(extra) >= 4 {
		id, size := binary.LittleEndian.Uint16(extra), int(binary.LittleEndian.Uint16(extra[2:]))
		extra = extra[4:]
		if size > len(extra) {
			break
		}
		if id == 1 {
			return extra[:size]
		}
		extra = extra[size:]
	}
	return nil
}

func descriptorLength(data []byte, file *zip.File, wide bool) int {
	if len(data) >= 4 && string(data[:4]) == "PK\x07\x08" {
		if n := descriptorFields(data[4:], file, wide); n != 0 {
			return 4 + n
		}
	}
	return descriptorFields(data, file, wide)
}

func descriptorFields(data []byte, file *zip.File, wide bool) int {
	little := binary.LittleEndian
	if len(data) < 12 || little.Uint32(data) != file.CRC32 {
		return 0
	}
	if len(data) >= 20 && wide && little.Uint64(data[4:]) == file.CompressedSize64 &&
		little.Uint64(data[12:]) == file.UncompressedSize64 {
		return 20
	}
	if !wide && uint64(little.Uint32(data[4:])) == file.CompressedSize64 &&
		uint64(little.Uint32(data[8:])) == file.UncompressedSize64 {
		return 12
	}
	return 0
}

func matchesLocalSize(local []byte, nameEnd, payload int, file *zip.File) bool {
	little := binary.LittleEndian
	if little.Uint32(local[14:]) != file.CRC32 {
		return false
	}
	wide := zip64Extra(local[nameEnd:payload])
	for _, size := range []struct {
		local   uint32
		central uint64
	}{
		{little.Uint32(local[22:]), file.UncompressedSize64},
		{little.Uint32(local[18:]), file.CompressedSize64},
	} {
		value := uint64(size.local)
		if size.local == 0xffffffff {
			if len(wide) < 8 {
				return false
			}
			value, wide = little.Uint64(wide), wide[8:]
		}
		if value != size.central {
			return false
		}
	}
	return true
}

func checkEntryCollisions(entries []zipEntry) error {
	sorted := slices.Clone(entries)
	slices.SortFunc(sorted, func(left, right zipEntry) int { return left.record.start - right.record.start })
	for i := 1; i < len(sorted); i++ {
		if sorted[i].record.start < sorted[i-1].record.end {
			return invalid(sorted[i].path, "overlapping ZIP entries with %q", sorted[i-1].path)
		}
	}

	slices.SortStableFunc(sorted, func(left, right zipEntry) int {
		return slices.CompareFunc(left.components, right.components, compareFolded)
	})
	for i := 1; i < len(sorted); i++ {
		first, second := sorted[i-1], sorted[i]
		shared := 0
		for shared < min(len(first.components), len(second.components)) &&
			compareFolded(first.components[shared], second.components[shared]) == 0 {
			if first.components[shared] != second.components[shared] {
				return invalid(second.path, "case-insensitive ZIP path collision with %q", first.path)
			}
			shared++
		}
		if shared == len(first.components) && (shared == len(second.components) || !first.directory) {
			return invalid(second.path, "ZIP path collision with %q", first.path)
		}
	}
	return nil
}

func compareFolded(left, right string) int {
	// Match Java's case-insensitive component comparison.
	fold := func(r rune) rune { return unicode.ToLower(unicode.ToUpper(r)) }
	return strings.Compare(strings.Map(fold, left), strings.Map(fold, right))
}

func readEntry(data []byte, entry zipEntry, remaining int64, capture bool) ([]byte, int64, error) {
	raw := bytes.NewReader(data[entry.record.payload : entry.record.payload+int(entry.file.CompressedSize64)])
	var input io.Reader = raw
	if entry.file.Method == zip.Deflate {
		decompressed := flate.NewReader(raw)
		defer decompressed.Close()
		input = decompressed
	}
	checksum := crc32.NewIEEE()
	var content bytes.Buffer
	var output io.Writer = checksum
	if capture {
		output = io.MultiWriter(checksum, &content)
	}
	limit := remaining
	if entry.directory {
		limit = 0
	}
	count, err := io.Copy(output, io.LimitReader(input, limit+1))
	switch {
	case entry.directory && count != 0:
		return nil, 0, invalid(entry.path, "directory contains file data")
	case count > remaining:
		return nil, 0, invalid(entry.path, "ZIP exceeds %d expanded bytes", MaxExpandedBytes)
	case err != nil || raw.Len() != 0 || uint64(count) != entry.file.UncompressedSize64 || checksum.Sum32() != entry.file.CRC32:
		return nil, 0, invalid(entry.path, "expanded size, CRC or compression does not match the ZIP directory")
	}
	return content.Bytes(), count, nil
}
