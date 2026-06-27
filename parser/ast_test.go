package parser

import (
	"testing"
	"text/scanner"
)

func TestString_String(t *testing.T) {
	type fields struct {
		LiteralPos scanner.Position
		Value      string
		RawString  bool
		Deleted    bool
	}
	tests := []struct {
		name   string
		fields fields
		want   string
	}{
		{
			name: "normal string",
			fields: fields{
				LiteralPos: mkpos(0, 1, 0),
				Value:      "abc\t",
				RawString:  false,
			},
			want: `"abc\t"@<input>:1:0`,
		},
		{
			name: "raw string",
			fields: fields{
				LiteralPos: mkpos(0, 1, 0),
				Value:      "abc\t",
				RawString:  true,
			},
			want: "`abc\t`@<input>:1:0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x := &String{
				LiteralPos: tt.fields.LiteralPos,
				Value:      tt.fields.Value,
				RawString:  tt.fields.RawString,
				Deleted:    tt.fields.Deleted,
			}
			if got := x.String(); got != tt.want {
				t.Errorf("String() = %v, want %v", got, tt.want)
			}
		})
	}
}
