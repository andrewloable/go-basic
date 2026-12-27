package runtime

import (
	"io"
	"reflect"
)

// GET and PUT with a variable. The variables are passed by address; their Go
// type gives the BASIC type and so the format in the file, which is the format
// of MKI$, MKL$, MKS$ and MKD$. A record is the list of its fields.

// FixedString is a STRING * Len variable.
type FixedString struct {
	Var *string
	Len int
}

// varBytes returns the file format of the variable that v points to.
func varBytes(v any) ([]byte, error) {
	switch p := v.(type) {
	case *int16:
		return MkiBytes(*p), nil
	case *int32:
		return MklBytes(*p), nil
	case *float32:
		return MksBytes(*p), nil
	case *float64:
		return MkdBytes(*p), nil
	case *string:
		return []byte(*p), nil
	case FixedString:
		return []byte(LsetStr(Space(p.Len), *p.Var)), nil
	}
	return nil, newError(13)
}

// setVar sets the variable that v points to from its file format.
func setVar(v any, b []byte) {
	switch p := v.(type) {
	case *int16:
		*p = CviBytes(b)
	case *int32:
		*p = CvlBytes(b)
	case *float32:
		*p = CvsBytes(b)
	case *float64:
		*p = CvdBytes(b)
	case *string:
		*p = string(b)
	case FixedString:
		*p.Var = string(b)
	}
}

// seekVar moves to the place of a GET or PUT of size bytes and returns the
// number of bytes to transfer: a RANDOM file always transfers a whole record.
// where is a record number (RANDOM) or a byte position (BINARY), both 1-based;
// 0 continues after the last access.
func (fm *FileManager) seekVar(num, where, size int) (bf *BasicFile, length int, err error) {
	if bf, err = fm.getFile(num); err != nil {
		return nil, 0, err
	}
	switch bf.Mode {
	case FileModeRandom:
		if size > bf.RecLen {
			return nil, 0, newError(59)
		}
		if where == 0 {
			where = bf.lastRec + 1
		}
		size = bf.RecLen
	case FileModeBinary:
		if where == 0 {
			return bf, size, nil
		}
	default:
		return nil, 0, newError(54)
	}
	return bf, size, bf.seek(int64(where))
}

// PutVar is PUT #num, where, variable. The rest of a RANDOM record is zeros.
func (fm *FileManager) PutVar(num, where int, vars ...any) error {
	var data []byte
	for _, v := range vars {
		b, err := varBytes(v)
		if err != nil {
			return err
		}
		data = append(data, b...)
	}
	bf, length, err := fm.seekVar(num, where, len(data))
	if err != nil {
		return err
	}
	if bf.readOnly {
		return newError(75)
	}
	if _, err := bf.Handle.Write(append(data, make([]byte, length-len(data))...)); err != nil {
		return err
	}
	bf.lastRec++ // used only for RANDOM; FileSeek set it to the record before
	return nil
}

// GetVar is GET #num, where, variable. Bytes after the end of the file are
// zero, and EOF is true.
func (fm *FileManager) GetVar(num, where int, vars ...any) error {
	size := 0
	sizes := make([]int, len(vars))
	for i, v := range vars {
		b, err := varBytes(v) // a string is read with its present length
		if err != nil {
			return err
		}
		sizes[i] = len(b)
		size += len(b)
	}
	bf, length, err := fm.seekVar(num, where, size)
	if err != nil {
		return err
	}
	if bf.noRead {
		return newError(75)
	}
	data := make([]byte, length)
	n, err := io.ReadFull(bf.Handle, data)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return err
	}
	if _, err := bf.Handle.Seek(int64(length-n), io.SeekCurrent); err != nil {
		return err
	}
	bf.lastRec++
	bf.pastEnd = n < length
	for i, v := range vars {
		setVar(v, data[:sizes[i]])
		data = data[sizes[i]:]
	}
	return nil
}

// LsetRecord is LSET of a record to a record of another TYPE: the fields in from
// are copied byte by byte to those in to. If from is shorter, the rest of to
// does not change.
func LsetRecord(to, from []any) {
	bytesOf := func(vars []any) (data []byte, ends []int) {
		for _, v := range vars {
			b, _ := varBytes(v) // the generator passes only types that it knows
			data = append(data, b...)
			ends = append(ends, len(data))
		}
		return data, ends
	}
	data, ends := bytesOf(to)
	source, _ := bytesOf(from)
	copy(data, source)
	start := 0
	for i, v := range to {
		setVar(v, data[start:ends[i]])
		start = ends[i]
	}
}

// FixStr returns s as the value of a STRING * n variable: cut, or filled with
// blanks.
func FixStr(s string, n int) string { return LsetStr(Space(n), s) }

// FixVar gives v, a STRING * n variable or an array of them, its fixed length: after
// its creation, and after a procedure has changed it as a STRING parameter.
func FixVar[T string | []string | [][]string | [][][]string | [][][][]string](v *T, n int) {
	fixValue(reflect.ValueOf(v).Elem(), n)
}

func fixValue(v reflect.Value, n int) {
	if v.Kind() == reflect.String {
		v.SetString(FixStr(v.String(), n))
		return
	}
	for i := range v.Len() {
		fixValue(v.Index(i), n)
	}
}
