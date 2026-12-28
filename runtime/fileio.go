// fileio.go — File I/O built-ins for the BASIC runtime.
//
// # Compiler Design Note: BASIC's File I/O Model
//
// Turbo BASIC supports three distinct file access styles, each opened with a
// different mode keyword:
//
//  1. Sequential (INPUT / OUTPUT / APPEND)
//     Files are read or written as a stream of comma-delimited or newline-
//     delimited text values. Think CSV. PRINT # writes, INPUT # reads.
//
//  2. Random access (RANDOM)
//     Files are divided into fixed-length records. FIELD maps variable names
//     to byte ranges within a record buffer. GET # reads a record by number;
//     PUT # writes one. This was BASIC's way of implementing flat-file databases.
//
//  3. Binary (BINARY)
//     Raw byte access at arbitrary positions. GET # / PUT # work on byte arrays.
//
// # File Handle Table (FileManager)
//
// BASIC identifies files by small integers called file numbers or handles:
//
//	OPEN "data.txt" FOR INPUT AS #1
//	LINE INPUT #1, a$
//	CLOSE #1
//
// The FileManager struct maintains a map[int]*BasicFile that plays the same
// role as the OS file descriptor table — it maps BASIC's numeric handles to
// the underlying Go *os.File objects plus associated buffering state.
//
// This is the same abstraction used in the C runtime (FILE*) and Python's
// io module: the language runtime owns the handle table so that the user
// program cannot forge or corrupt file state.
//
// # Generated Code Integration
//
// The code generator declares a *FileManager global in each generated program:
//
//	var _fm = rt.NewFileManager()
//
// OPEN, CLOSE, GET, PUT, PRINT #, INPUT # are all translated to method calls
// on _fm, e.g. _fm.FileOpen(1, "data.txt", rt.FileModeInput, 0).

package runtime

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// FileMode represents the mode a file was opened in.
type FileMode int

const (
	FileModeInput  FileMode = iota // sequential read
	FileModeOutput                 // sequential write (truncate)
	FileModeAppend                 // sequential write (append)
	FileModeRandom                 // random access (fixed-length records)
	FileModeBinary                 // raw binary access
)

// OpenMode returns the mode for the string in OPEN mode$, #1, name$. Its first letter
// counts. FileOpen reports any other one as a bad file mode.
func OpenMode(mode string) FileMode {
	if mode != "" {
		switch mode[0] | 0x20 {
		case 'i':
			return FileModeInput
		case 'o':
			return FileModeOutput
		case 'a':
			return FileModeAppend
		case 'r':
			return FileModeRandom
		case 'b':
			return FileModeBinary
		}
	}
	return -1
}

// writesOnly reports whether m is OUTPUT or APPEND.
func (m FileMode) writesOnly() bool { return m == FileModeOutput || m == FileModeAppend }

// BasicFile represents an open file in the BASIC runtime.
type BasicFile struct {
	Handle   *os.File
	Mode     FileMode
	RecLen   int        // record length for RANDOM mode (default 128)
	FieldBuf []byte     // record buffer for RANDOM access
	Fields   []FieldDef // all active FIELD layouts of FieldBuf
	text     *record    // the position of PRINT # and INPUT # in FieldBuf
	Reader   *bufio.Reader
	Writer   *bufio.Writer
	Number   int
	printer  *Printer
	lastRec  int  // RANDOM: last record read or written, 0 after OPEN
	pastEnd  bool // RANDOM and BINARY: the last GET met the end of the file
	readOnly bool // the file cannot be written
	noRead   bool // ACCESS WRITE
	keyboard bool // KYBD:
}

// FieldDef describes a FIELD variable mapping within a record buffer.
type FieldDef struct {
	Name   string
	Offset int
	Length int
	Var    *string // the BASIC variable; it shows this part of the buffer
	seq    int     // number of the FIELD statement; the latest is the highest
}

// FileManager manages all open BASIC files indexed by their BASIC file numbers.
//
// The map key is the BASIC file number (e.g. 1 for OPEN … AS #1). Using a map
// rather than a slice means file numbers can be arbitrary integers and there is
// no fixed upper limit. CLOSE #0 (or CLOSE with no argument) closes all files
// via FileCloseAll, mirroring DOS BASIC behaviour on program exit.
type FileManager struct {
	files     map[int]*BasicFile
	lastField int // seq of the latest FIELD statement
}

// NewFileManager creates a new FileManager.
func NewFileManager() *FileManager {
	return &FileManager{
		files: make(map[int]*BasicFile),
	}
}

// FileOpen opens a file, registers it under the given BASIC file number, and
// sets up buffered readers/writers appropriate for the access mode.
//
// BASIC: OPEN name FOR mode AS #num [LEN = recLen]
//
// The recLen parameter is only meaningful for FileModeRandom; for other modes
// it is ignored and defaults to 128 if zero (DOS BASIC's default record size).
// Opening a number that is already in use is an error (File already open), and
// also a file that is open under another number, if one of the two is opened for
// OUTPUT or APPEND.
//
// access is the ACCESS clause: "READ", "WRITE" or "READ WRITE". Without it, a RANDOM
// or BINARY file that cannot be written is opened to read it.
func (fm *FileManager) FileOpen(num int, name string, mode FileMode, recLen int, access ...string) error {
	if num < 1 || num > 255 {
		return newError(52)
	}
	if _, exists := fm.files[num]; exists {
		return newError(55)
	}
	if recLen < 0 {
		return newError(5)
	}
	if recLen == 0 {
		recLen = 128
	}
	if name == "" {
		return newError(64)
	}
	name = dosPath(name)
	switch device := deviceOf(name); device {
	case "":
	case "NUL":
		name = os.DevNull
	case "COM":
		return newError(68)
	default:
		return fm.openDevice(num, device, mode)
	}
	if info, err := os.Stat(name); err == nil {
		if info.IsDir() {
			return newError(75)
		}
		if info.Mode().IsRegular() && fm.isBusy(info, mode) {
			return newError(55)
		}
	}

	var f *os.File
	var err error
	readOnly, noRead := false, false

	switch mode {
	case FileModeInput:
		f, err = os.Open(name)
	case FileModeOutput:
		if name == os.DevNull { // os.Create fails in Windows, as it truncates the file
			f, err = os.OpenFile(name, os.O_WRONLY, 0)
		} else {
			f, err = os.Create(name)
		}
	case FileModeAppend:
		f, err = os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	case FileModeRandom, FileModeBinary:
		switch {
		case len(access) > 0 && access[0] == "READ":
			readOnly = true
			f, err = os.Open(name)
		case len(access) > 0 && access[0] == "WRITE":
			noRead = true
			f, err = os.OpenFile(name, os.O_WRONLY|os.O_CREATE, 0644)
		default:
			f, err = os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0644)
			if err != nil && ErrorCode(err) == 70 && len(access) == 0 { // also on a read-only disk
				if r, readErr := os.Open(name); readErr == nil {
					f, err, readOnly = r, nil, true
				}
			}
		}
	default:
		return newError(54)
	}

	if err != nil {
		// The other modes create the file, so only its directory can be missing.
		_, dirErr := os.Stat(filepath.Dir(name))
		if mode != FileModeInput && !readOnly || dirErr != nil {
			return PathError(err)
		}
		return err
	}

	bf := &BasicFile{
		Handle: f,
		Mode:   mode,
		RecLen: recLen,
		Number: num,

		readOnly: readOnly,
		noRead:   noRead,
	}

	if mode == FileModeRandom {
		bf.FieldBuf = make([]byte, recLen)
		bf.startRecord()
	}

	if mode == FileModeAppend {
		// O_APPEND writes at the end anyway; this makes LOC and SEEK() right
		// before the first write.
		if _, err := f.Seek(0, io.SeekEnd); err != nil {
			f.Close()
			return err
		}
	}
	if mode == FileModeInput {
		bf.Reader = bufio.NewReader(&textReader{file: f})
	}
	if mode == FileModeOutput || mode == FileModeAppend {
		bf.Writer = bufio.NewWriter(f)
	}

	fm.files[num] = bf
	return nil
}

// record is the text of PRINT # to, or of INPUT # from, the record buffer of a RANDOM
// file. They have one position in the buffer, which GET and PUT set to its start.
type record struct {
	file *BasicFile
	pos  int
	full bool
}

func (r *record) Read(p []byte) (int, error) {
	n := copy(p, r.file.FieldBuf[r.pos:])
	r.pos += n
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func (r *record) Write(p []byte) (int, error) {
	if r.full = r.full || r.pos+len(p) > len(r.file.FieldBuf); !r.full {
		copy(r.file.FieldBuf[r.pos:], p)
		r.pos += len(p)
		r.file.refresh(r.pos-len(p), r.pos)
	}
	return len(p), nil
}

// Flush reports text that did not fit in the record.
func (r *record) Flush() error {
	if r.full {
		r.full = false
		return newError(50)
	}
	return nil
}

// startRecord moves PRINT # and INPUT # to the start of the record buffer.
func (bf *BasicFile) startRecord() {
	bf.text = &record{file: bf}
	bf.Reader = bufio.NewReader(bf.text)
	bf.printer = NewPrinter(bf.text, "\r\n")
}

// changeRecord makes INPUT # read the bytes again that it has read ahead. It must be
// called before the record buffer changes.
func (bf *BasicFile) changeRecord() {
	if bf.text != nil {
		bf.text.pos -= bf.Reader.Buffered()
		bf.Reader.Reset(bf.text)
	}
}

// endOfInput converts the end of a record, which is no end of the file.
func (bf *BasicFile) endOfInput(err error) error {
	if err == io.EOF && bf.text != nil {
		return newError(50)
	}
	return err
}

// dosPath returns the path as the operating system knows it: with its separator, and in
// UTF-8 also if the user typed the name, which gives characters of code page 437.
func dosPath(name string) string {
	name = cp437ToUTF8(name)
	if os.PathSeparator == '/' {
		return strings.ReplaceAll(name, "\\", "/")
	}
	return name
}

// deviceOf returns "SCRN", "KYBD", "CON", "NUL" or "COM" if name is a device of DOS or
// BASIC, and "" for a file. The printer is the screen, as for LPRINT.
func deviceOf(name string) string {
	name, colon := strings.CutSuffix(strings.ToUpper(name), ":")
	switch name {
	case "CON", "NUL":
		return name
	case "PRN", "LPT1", "LPT2", "LPT3":
		return "SCRN"
	}
	if name, _, found := strings.Cut(name, ":"); found && len(name) == 4 {
		switch name[:3] {
		case "COM": // COM1:9600,N,8,1
			return "COM"
		case "LPT":
			return "SCRN"
		}
	}
	if colon {
		switch name {
		case "SCRN", "KYBD":
			return name
		case "CONS":
			return "CON"
		case "COM1", "COM2":
			return "COM"
		}
	}
	return ""
}

// openDevice opens the keyboard or the screen as a file.
func (fm *FileManager) openDevice(num int, device string, mode FileMode) error {
	bf := &BasicFile{Mode: FileModeOutput, RecLen: 128, Number: num}
	switch {
	case mode == FileModeInput && device != "SCRN":
		bf.Mode = FileModeInput
		bf.Reader = bufio.NewReader(&textReader{file: &keyboardReader{}})
		bf.keyboard = true
	case mode != FileModeInput && device != "KYBD":
		bf.printer = NewPrinter(screenWriter{}, "\n")
	default:
		return newError(54)
	}
	// For the statements that need a file, such as CLOSE and LOF.
	f, err := os.Open(os.DevNull)
	if err != nil {
		return err
	}
	bf.Handle = f
	fm.files[num] = bf
	return nil
}

// keyboardReader reads the lines that the user types.
type keyboardReader struct{ rest string }

func (k *keyboardReader) Read(p []byte) (int, error) {
	if k.rest == "" {
		line, err := readLine(false)
		if err != nil {
			return 0, err
		}
		k.rest = line + "\n"
	}
	n := copy(p, k.rest)
	k.rest = k.rest[n:]
	return n, nil
}

// screenWriter prints on the screen.
type screenWriter struct{}

func (screenWriter) Write(p []byte) (int, error) {
	Out.write(string(p))
	return len(p), nil
}

// isBusy reports whether the file info is open in a way that forbids to open it
// in the given mode too.
func (fm *FileManager) isBusy(info os.FileInfo, mode FileMode) bool {
	for _, bf := range fm.files {
		if !mode.writesOnly() && !bf.Mode.writesOnly() {
			continue
		}
		if other, err := bf.Handle.Stat(); err == nil && os.SameFile(info, other) {
			return true
		}
	}
	return false
}

// FileClose closes the file with the given BASIC file number.
// BASIC: CLOSE #num — flushes any buffered output before closing.
// If num is 0, all open files are closed (CLOSE with no argument).
func (fm *FileManager) FileClose(num int) error {
	if num == 0 {
		return fm.FileCloseAll()
	}

	bf, ok := fm.files[num]
	if !ok {
		return newError(52)
	}

	if bf.Writer != nil {
		if err := bf.Writer.Flush(); err != nil {
			bf.Handle.Close()
			delete(fm.files, num)
			return err
		}
	}
	err := bf.Handle.Close()
	delete(fm.files, num)
	return err
}

// FileCloseIfOpen is the CLOSE statement: closing a file that is not open is
// legal in BASIC and does nothing.
func (fm *FileManager) FileCloseIfOpen(num int) error {
	if _, ok := fm.files[num]; !ok && num != 0 {
		return nil
	}
	return fm.FileClose(num)
}

// FileCloseAll closes all open files.
func (fm *FileManager) FileCloseAll() error {
	var firstErr error
	for num, bf := range fm.files {
		if bf.Writer != nil {
			if err := bf.Writer.Flush(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if err := bf.Handle.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		delete(fm.files, num)
	}
	return firstErr
}

// getFile returns the open file for the given number, or an error.
func (fm *FileManager) getFile(num int) (*BasicFile, error) {
	bf, ok := fm.files[num]
	if !ok {
		return nil, newError(52)
	}
	return bf, nil
}

// --- Sequential I/O ---

// textReader reads a file that is open for INPUT. As in DOS, the character 26
// (Ctrl-Z) is the end of the text.
type textReader struct {
	file  io.Reader
	ended bool
}

func (r *textReader) Read(p []byte) (int, error) {
	if r.ended {
		return 0, io.EOF
	}
	n, err := r.file.Read(p)
	if i := bytes.IndexByte(p[:n], 26); i >= 0 {
		r.ended = true
		return i, io.EOF
	}
	return n, err
}

// FileInput reads the next comma- or newline-delimited token from a sequential file.
// BASIC: INPUT #num, var — reads one value per call; the caller (generated code)
// converts the raw string to the target variable's type (float, int, string).
//
// The parser here handles quoted strings (with doubled-quote escaping) so that
// strings written with WRITE # (which quote-wraps strings) can be read back
// faithfully with INPUT #. Blanks and line ends before an item are skipped, as
// the manuals of QuickBASIC and Turbo BASIC say. Blanks after an item without quotes
// do not belong to it, as for INPUT. (PC-BASIC takes an empty line as an
// empty item.)
func (fm *FileManager) FileInput(num int) (string, error) {
	bf, err := fm.getFile(num)
	if err != nil {
		return "", err
	}
	if bf.Reader == nil {
		return "", fmt.Errorf("file #%d not open for input: %w", num, newError(54))
	}

	var sb strings.Builder
	quoted := false

	if _, err := bf.skip(" \t\r\n"); err != nil {
		return "", bf.endOfInput(err) // io.EOF: input past end of file
	}
	for {
		ch, err := bf.Reader.ReadByte()
		if err != nil {
			if err == io.EOF {
				break
			}
			return "", err
		}

		if !quoted {
			if ch == ',' || ch == '\n' {
				break
			}
			if ch == '\r' {
				// peek for LF
				next, err := bf.Reader.ReadByte()
				if err == nil && next != '\n' {
					bf.Reader.UnreadByte()
				}
				break
			}
			if ch == '"' && sb.Len() == 0 {
				quoted = true
				continue
			}
		} else {
			if ch == '"' {
				// check for doubled quote
				next, err := bf.Reader.ReadByte()
				if err != nil || next != '"' {
					if err == nil {
						bf.Reader.UnreadByte()
						if err := bf.endItem(); err != nil {
							return "", err
						}
					}
					break
				}
				// doubled quote -> literal quote
				sb.WriteByte('"')
				continue
			}
		}
		sb.WriteByte(ch)
	}

	if !quoted {
		return strings.TrimRight(sb.String(), " \t"), nil
	}
	return sb.String(), nil
}

// skip reads over the characters of set and returns the next one, which stays in
// the buffer.
func (bf *BasicFile) skip(set string) (byte, error) {
	for {
		next, err := bf.Reader.Peek(1)
		if err != nil {
			return 0, err
		}
		if strings.IndexByte(set, next[0]) < 0 {
			return next[0], nil
		}
		bf.Reader.Discard(1)
	}
}

// endItem reads over the blanks after an item of INPUT # and the comma or line
// end that follows them.
func (bf *BasicFile) endItem() error {
	ch, err := bf.skip(" \t")
	if err == nil && (ch == ',' || ch == '\r' || ch == '\n') {
		bf.Reader.Discard(1)
		if ch == '\r' {
			if ch, err = bf.skip(""); err == nil && ch == '\n' {
				bf.Reader.Discard(1)
			}
		}
	}
	if err == io.EOF {
		return nil
	}
	return err
}

// FileInputNumber reads the next item for a numeric variable of INPUT #. PRINT #
// writes blanks between numbers, so blanks and line ends before the number are
// skipped, and it ends at a blank, a comma or the line end.
func (fm *FileManager) FileInputNumber(num int) (string, error) {
	bf, err := fm.getFile(num)
	if err != nil {
		return "", err
	}
	if bf.Reader == nil {
		return "", fmt.Errorf("file #%d not open for input: %w", num, newError(54))
	}
	ch, err := bf.skip(" \t\r\n")
	if err != nil {
		return "", bf.endOfInput(err) // io.EOF: input past end of file
	}
	if ch == '"' {
		return fm.FileInput(num)
	}
	var item []byte
	for err == nil && strings.IndexByte(" \t,\r\n", ch) < 0 {
		item = append(item, ch)
		bf.Reader.Discard(1)
		ch, err = bf.skip("")
	}
	if err != nil && err != io.EOF {
		return "", err
	}
	return string(item), bf.endItem()
}

// FileLineInput reads a full line from a sequential file.
func (fm *FileManager) FileLineInput(num int) (string, error) {
	bf, err := fm.getFile(num)
	if err != nil {
		return "", err
	}
	if bf.Reader == nil {
		return "", fmt.Errorf("file #%d not open for input: %w", num, newError(54))
	}

	// A line ends with CR LF, or with one of them.
	var line []byte
	for {
		ch, err := bf.Reader.ReadByte()
		switch {
		case err == io.EOF && len(line) > 0:
			return string(line), nil // last line without a line end
		case err != nil:
			return string(line), bf.endOfInput(err)
		case ch == '\r':
			if next, err := bf.Reader.Peek(1); err == nil && next[0] == '\n' {
				bf.Reader.Discard(1)
			}
			return string(line), nil
		case ch == '\n':
			return string(line), nil
		}
		line = append(line, ch)
	}
}

// Printer returns the Printer of a file that is open for writing.
// BASIC: PRINT #num — the same rules as PRINT on the screen, with CRLF line ends.
// The caller must call Flush at the end of the statement.
func (fm *FileManager) Printer(num int) (*Printer, error) {
	bf, err := fm.getFile(num)
	if err != nil {
		return nil, err
	}
	if bf.Mode == FileModeInput {
		return nil, newError(54)
	}
	if bf.readOnly {
		return nil, newError(75)
	}
	bf.changeRecord()
	if bf.printer == nil {
		bf.printer = NewPrinter(fm.getWriter(bf), "\r\n")
	}
	return bf.printer, nil
}

// FileWrite writes values in WRITE # format: strings are double-quoted and values
// are comma-separated, terminated with CRLF.
// BASIC: WRITE #num, expr [, expr …] — produces machine-readable output suitable
// for reading back with INPUT #. Strings are quoted; doubled quotes inside strings
// are escaped as "". Numbers are written without leading spaces.
func (fm *FileManager) FileWrite(num int, values ...interface{}) error {
	p, err := fm.Printer(num)
	if err != nil {
		return err
	}
	p.Write(values...)
	return p.Flush()
}

func (fm *FileManager) getWriter(bf *BasicFile) *bufio.Writer {
	if bf.Writer != nil {
		return bf.Writer
	}
	bf.Writer = bufio.NewWriter(bf.Handle)
	return bf.Writer
}

// --- Random Access I/O ---

// Field adds a layout of the record buffer. Earlier layouts stay active, but a
// variable belongs only to the latest FIELD statement that names it.
func (fm *FileManager) Field(num int, fields []FieldDef) error {
	bf, err := fm.getFile(num)
	if err != nil {
		return err
	}
	if bf.Mode != FileModeRandom {
		return fmt.Errorf("file #%d not open for random access: %w", num, newError(54))
	}

	// Validate total field length doesn't exceed record length
	total := 0
	for i := range fields {
		if fields[i].Length < 0 {
			return newError(5)
		}
		fields[i].Offset = total
		total += fields[i].Length
	}
	if total > bf.RecLen {
		return newError(50)
	}

	fm.lastField++
	for i := range fields {
		f := &fields[i]
		f.seq = fm.lastField
		if f.Var != nil {
			*f.Var = "" // also for a field without bytes, which refresh skips
			for _, other := range fm.files {
				other.Fields = slices.DeleteFunc(other.Fields, func(o FieldDef) bool { return o.Var == f.Var })
			}
		}
	}
	bf.Fields = append(bf.Fields, fields...)
	bf.refresh(0, bf.RecLen)
	return nil
}

// refresh copies the record buffer to the variables of all fields that overlap
// the bytes from start up to end.
func (bf *BasicFile) refresh(start, end int) {
	for _, f := range bf.Fields {
		if f.Var != nil && f.Offset < end && f.Offset+f.Length > start {
			*f.Var = string(bf.FieldBuf[f.Offset : f.Offset+f.Length])
		}
	}
}

// findField returns the field of file num that matches, or for num 0 that of
// any open file. Of several matches it takes the last one.
func (fm *FileManager) findField(num int, match func(FieldDef) bool) (file *BasicFile, field FieldDef) {
	for n, bf := range fm.files {
		if num != 0 && n != num {
			continue
		}
		for _, f := range bf.Fields {
			if f.seq >= field.seq && match(f) {
				file, field = bf, f
			}
		}
	}
	return file, field
}

// namedField is findField for a field name.
func (fm *FileManager) namedField(num int, name string) (*BasicFile, FieldDef, error) {
	bf, f := fm.findField(num, func(f FieldDef) bool { return strings.EqualFold(f.Name, name) })
	if bf != nil {
		return bf, f, nil
	}
	if _, err := fm.getFile(num); err != nil {
		return nil, f, err
	}
	return nil, f, fmt.Errorf("field %q not defined for file #%d", name, num)
}

// RecNum converts the record number written in a GET or PUT statement to the
// argument of RandomGet and RandomPut. There 0 means "the next record", but in
// a BASIC program record 0 is a bad record number.
func RecNum(rec int) int {
	if rec == 0 {
		return -1
	}
	return rec
}

// RandomGet reads a record from a random-access file into the field buffer.
// Record numbers are 1-based; 0 means the record after the last one used.
func (fm *FileManager) RandomGet(num int, rec int) error {
	bf, err := fm.getFile(num)
	if err != nil {
		return err
	}
	if bf.Mode != FileModeRandom {
		return fmt.Errorf("file #%d not open for random access: %w", num, newError(54))
	}

	if rec == 0 {
		rec = bf.lastRec + 1
	}
	if rec < 1 {
		return newError(63)
	}

	offset := int64(rec-1) * int64(bf.RecLen)
	_, err = bf.Handle.Seek(offset, io.SeekStart)
	if err != nil {
		return err
	}

	if bf.noRead {
		return newError(75)
	}
	n, err := bf.Handle.Read(bf.FieldBuf)
	if err != nil && err != io.EOF {
		return err
	}
	clear(bf.FieldBuf[n:]) // a record that is not in the file has zero bytes
	bf.lastRec = rec
	bf.pastEnd = n < bf.RecLen
	bf.startRecord()
	bf.refresh(0, bf.RecLen)
	return nil
}

// RandomPut writes the field buffer to a record in a random-access file.
// Record numbers are 1-based; 0 means the record after the last one used.
func (fm *FileManager) RandomPut(num int, rec int) error {
	bf, err := fm.getFile(num)
	if err != nil {
		return err
	}
	if bf.Mode != FileModeRandom {
		return fmt.Errorf("file #%d not open for random access: %w", num, newError(54))
	}

	if rec == 0 {
		rec = bf.lastRec + 1
	}
	if rec < 1 {
		return newError(63)
	}

	offset := int64(rec-1) * int64(bf.RecLen)
	_, err = bf.Handle.Seek(offset, io.SeekStart)
	if err != nil {
		return err
	}

	if bf.readOnly {
		return newError(75)
	}
	if _, err = bf.Handle.Write(bf.FieldBuf); err != nil {
		return err
	}
	bf.lastRec = rec
	bf.startRecord()
	return nil
}

// setField writes value, justified by LsetStr or RsetStr, to the buffer.
func (bf *BasicFile) setField(f FieldDef, value string, justify func(old, value string) string) {
	bf.changeRecord()
	part := bf.FieldBuf[f.Offset : f.Offset+f.Length]
	copy(part, justify(string(part), value))
	bf.refresh(f.Offset, f.Offset+f.Length)
}

// Lset left-justifies a string into a field variable, padding with spaces.
// If num is 0, the latest FIELD statement with that name selects the file.
func (fm *FileManager) Lset(num int, fieldName string, value string) error {
	bf, f, err := fm.namedField(num, fieldName)
	if err == nil {
		bf.setField(f, value, LsetStr)
	}
	return err
}

// Rset right-justifies a string into a field variable, padding with spaces.
// If num is 0, the latest FIELD statement with that name selects the file.
func (fm *FileManager) Rset(num int, fieldName string, value string) error {
	bf, f, err := fm.namedField(num, fieldName)
	if err == nil {
		bf.setField(f, value, RsetStr)
	}
	return err
}

// LsetVar is the LSET statement. If v is a FIELD variable, value goes to the
// record buffer; otherwise v keeps its length.
func (fm *FileManager) LsetVar(v *string, value string) { fm.justifyVar(v, value, LsetStr) }

// RsetVar is the RSET statement.
func (fm *FileManager) RsetVar(v *string, value string) { fm.justifyVar(v, value, RsetStr) }

// MidVar is the MID$ statement in a program with FIELD.
func (fm *FileManager) MidVar(v *string, start, length int, value string) {
	fm.justifyVar(v, value, func(old, value string) string { return MidSet(old, start, length, value) })
}

func (fm *FileManager) justifyVar(v *string, value string, justify func(old, value string) string) {
	if bf, f := fm.findField(0, func(f FieldDef) bool { return f.Var == v }); bf != nil {
		bf.setField(f, value, justify)
		return
	}
	*v = justify(*v, value)
}

// LsetStr is LSET for a string that is not a FIELD variable: value is
// left-justified within the current length of old.
func LsetStr(old, value string) string {
	if len(value) >= len(old) {
		return value[:len(old)]
	}
	return value + strings.Repeat(" ", len(old)-len(value))
}

// RsetStr is RSET for a string that is not a FIELD variable.
func RsetStr(old, value string) string {
	if len(value) >= len(old) {
		return value[:len(old)]
	}
	return strings.Repeat(" ", len(old)-len(value)) + value
}

// --- Binary I/O ---

// BinaryGetCur reads size bytes from the current file position in a binary file.
func (fm *FileManager) BinaryGetCur(num int, size int) (string, error) {
	bf, err := fm.getFile(num)
	if err != nil {
		return "", err
	}
	if bf.Mode != FileModeBinary {
		return "", fmt.Errorf("file #%d not open for binary access: %w", num, newError(54))
	}
	if size < 0 {
		return "", newError(5)
	}
	if bf.noRead {
		return "", newError(75)
	}
	buf := make([]byte, size)
	n, err := io.ReadFull(bf.Handle, buf)
	// GET$ at the end of the file is no error: the string is shorter or empty.
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return "", err
	}
	bf.pastEnd = n < size
	return string(buf[:n]), nil
}

// BinaryPutCur writes a string at the current file position in a binary file.
func (fm *FileManager) BinaryPutCur(num int, data string) error {
	bf, err := fm.getFile(num)
	if err != nil {
		return err
	}
	if bf.Mode != FileModeBinary {
		return fmt.Errorf("file #%d not open for binary access: %w", num, newError(54))
	}
	if bf.readOnly {
		return newError(75)
	}
	_, err = bf.Handle.Write([]byte(data))
	return err
}

// --- File Status Functions ---

// Eof returns true if end-of-file has been reached for the given file number. A
// file that is open for OUTPUT or APPEND has the wrong mode. For a RANDOM or
// BINARY file it is true only after a GET that could not read all its bytes; SEEK
// and a complete GET make it false again.
func (fm *FileManager) Eof(num int) (bool, error) {
	bf, err := fm.getFile(num)
	if err != nil {
		return false, err
	}
	if bf.Mode.writesOnly() {
		return false, newError(54)
	}

	if bf.Reader != nil && bf.Mode != FileModeRandom {
		_, err := bf.Reader.Peek(1)
		return err == io.EOF, nil
	}

	return bf.pastEnd, nil
}

// Loc returns the current record/byte position for the given file number.
// For random files, returns the last record number read/written, and for binary
// files the byte position. For sequential files it is the number of 128-byte blocks:
// the ones that were read from, or that are full if the file is written.
func (fm *FileManager) Loc(num int) (int64, error) {
	bf, err := fm.getFile(num)
	if err != nil {
		return 0, err
	}

	if bf.Mode == FileModeRandom {
		return int64(bf.lastRec), nil
	}
	pos, err := bf.pos()
	if bf.Mode != FileModeBinary {
		if bf.Reader != nil {
			pos += 127
		}
		pos /= 128
	}
	return pos, err
}

// pos returns the byte position of the program in the file. The position of
// the handle differs from it by the buffered data.
func (bf *BasicFile) pos() (int64, error) {
	pos, err := bf.Handle.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}
	if bf.Reader != nil {
		pos -= int64(bf.Reader.Buffered())
	}
	if bf.Writer != nil {
		pos += int64(bf.Writer.Buffered())
	}
	return pos, nil
}

// FreeFile returns the lowest file number from 1 to 255 that is not in use
// (BASIC's FREEFILE).
func (fm *FileManager) FreeFile() int {
	for num := 1; num <= 255; num++ {
		if _, used := fm.files[num]; !used {
			return num
		}
	}
	panic(newError(67))
}

// Lof returns the length of the file in bytes.
func (fm *FileManager) Lof(num int) (int64, error) {
	bf, err := fm.getFile(num)
	if err != nil {
		return 0, err
	}

	if bf.Writer != nil {
		if err := bf.Writer.Flush(); err != nil {
			return 0, err
		}
	}
	info, err := bf.Handle.Stat()
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// FileSeek sets the file position for binary/random files.
// Position is 1-based for BASIC compatibility.
func (fm *FileManager) FileSeek(num int, pos int64) error {
	bf, err := fm.getFile(num)
	if err != nil {
		return err
	}

	if err := bf.seek(pos); err != nil {
		return err
	}
	bf.pastEnd = false
	return nil
}

// seek moves to a record or byte position, 1-based. EOF does not change.
func (bf *BasicFile) seek(pos int64) (err error) {
	if pos < 1 {
		return newError(63)
	}

	if bf.Mode == FileModeRandom {
		_, err = bf.Handle.Seek((pos-1)*int64(bf.RecLen), io.SeekStart)
		if err == nil {
			bf.lastRec = int(pos - 1)
		}
	} else {
		_, err = bf.Handle.Seek(pos-1, io.SeekStart)
		if bf.Reader != nil {
			bf.Reader.Reset(&textReader{file: bf.Handle}) // drop data read ahead at the old position
		}
	}
	return err
}

// FileSeekPos returns the current seek position (1-based).
func (fm *FileManager) FileSeekPos(num int) (int64, error) {
	bf, err := fm.getFile(num)
	if err != nil {
		return 0, err
	}

	if bf.Mode == FileModeRandom {
		return int64(bf.lastRec) + 1, nil
	}
	pos, err := bf.pos()
	return pos + 1, err
}

// --- File System Statements ---

// Kill deletes files (BASIC's KILL). The last element of name may contain the
// wildcards * and ?. Directories are never deleted, and as in DOS, where KILL
// skips hidden files, * and ? do not match a leading dot.
func (fm *FileManager) Kill(name string) error {
	name = dosPath(name)
	dir, pattern := filepath.Split(name)
	if !strings.ContainsAny(pattern, "*?") {
		if info, err := os.Lstat(name); err != nil {
			return err
		} else if info.IsDir() {
			return newError(53)
		} else if fm.isBusy(info, FileModeOutput) {
			return newError(55)
		}
		return os.Remove(name)
	}

	if pattern == "*.*" {
		pattern = "*" // DOS: also names without an extension
	}
	pattern = strings.ReplaceAll(pattern, "[", "[[]") // no wildcard in BASIC
	fold := func(s string) string { return s }
	if anyCaseNames {
		fold = strings.ToUpper
	}
	if dir == "" {
		dir = "."
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	found := false
	for _, e := range entries {
		if e.IsDir() || e.Name()[0] == '.' && pattern[0] != '.' {
			continue
		}
		if ok, err := filepath.Match(fold(pattern), fold(e.Name())); err != nil {
			return newError(64)
		} else if !ok {
			continue
		}
		found = true
		if info, err := e.Info(); err == nil && fm.isBusy(info, FileModeOutput) {
			return newError(55)
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	if !found {
		return newError(53)
	}
	return nil
}

// RenameFile is BASIC's NAME old AS new. It never replaces an existing file.
func (fm *FileManager) RenameFile(oldName, newName string) error {
	oldName, newName = dosPath(oldName), dosPath(newName)
	if info, err := os.Lstat(oldName); err != nil {
		return err
	} else if fm.isBusy(info, FileModeOutput) {
		return newError(55)
	}
	if _, err := os.Lstat(newName); err == nil {
		return newError(58)
	}
	return PathError(os.Rename(oldName, newName))
}

// Chdir is BASIC's CHDIR.
func Chdir(name string) error { return PathError(os.Chdir(dosPath(name))) }

// Mkdir is BASIC's MKDIR.
func Mkdir(name string) error { return PathError(os.Mkdir(dosPath(name), 0o755)) }

// Rmdir removes an empty directory (BASIC's RMDIR).
func Rmdir(name string) error {
	name = dosPath(name)
	if info, err := os.Lstat(name); err == nil && !info.IsDir() {
		return newError(76)
	}
	err := os.Remove(name)
	if errors.Is(err, syscall.EINVAL) && !strings.Contains(name, "\x00") {
		return newError(75) // RMDIR "."
	}
	return PathError(err)
}

// --- Helper functions for binary encoding (used with MKI$/MKL$/MKS$/MKD$ and CVI/CVL/CVS/CVD) ---

// MkiBytes encodes a 16-bit integer to 2 bytes (little-endian).
func MkiBytes(v int16) []byte {
	buf := make([]byte, 2)
	binary.LittleEndian.PutUint16(buf, uint16(v))
	return buf
}

// MklBytes encodes a 32-bit integer to 4 bytes (little-endian).
func MklBytes(v int32) []byte {
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, uint32(v))
	return buf
}

// MksBytes encodes a 32-bit float to 4 bytes (little-endian).
func MksBytes(v float32) []byte {
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, math.Float32bits(v))
	return buf
}

// MkdBytes encodes a 64-bit float to 8 bytes (little-endian).
func MkdBytes(v float64) []byte {
	buf := make([]byte, 8)
	binary.LittleEndian.PutUint64(buf, math.Float64bits(v))
	return buf
}

// CviBytes decodes 2 bytes to a 16-bit integer (little-endian).
func CviBytes(b []byte) int16 {
	if len(b) < 2 {
		return 0
	}
	return int16(binary.LittleEndian.Uint16(b))
}

// CvlBytes decodes 4 bytes to a 32-bit integer (little-endian).
func CvlBytes(b []byte) int32 {
	if len(b) < 4 {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(b))
}

// CvsBytes decodes 4 bytes to a 32-bit float (little-endian).
func CvsBytes(b []byte) float32 {
	if len(b) < 4 {
		return 0
	}
	return math.Float32frombits(binary.LittleEndian.Uint32(b))
}

// CvdBytes decodes 8 bytes to a 64-bit float (little-endian).
func CvdBytes(b []byte) float64 {
	if len(b) < 8 {
		return 0
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(b))
}
