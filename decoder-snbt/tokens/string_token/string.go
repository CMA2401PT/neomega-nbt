package string_token

import "neomega-nbt/decoder-snbt/tokens"

// abc"
type StringD struct {
	slash   bool
	Receiver func(byte)
}

func (o *StringD) Feed(b byte) tokens.Status {
	if o.slash {
		o.slash = false
		switch b {
		case 'b':
			o.Receiver('\b')
		case 'f':
			o.Receiver('\f')
		case 'n':
			o.Receiver('\n')
		case 'r':
			o.Receiver('\r')
		case 's':
			o.Receiver(' ')
		case 't':
			o.Receiver('\t')
		default:
			o.Receiver(b)
		}
		return tokens.RET_FEED_MORE
	}
	if b == '\\' {
		o.slash = true
		return tokens.RET_FEED_MORE
	}
	if b == '"' {
		return tokens.RET_TERM_OK
	}
	o.Receiver(b)
	return tokens.RET_FEED_MORE
}

func (o *StringD) AcceptZero() bool {
	return false
}

// abc'
type StringS struct {
	slash   bool
	Receiver func(byte)
}

func (o *StringS) Feed(b byte) tokens.Status {
	if o.slash {
		o.slash = false
		switch b {
		case 'b':
			o.Receiver('\b')
		case 'f':
			o.Receiver('\f')
		case 'n':
			o.Receiver('\n')
		case 'r':
			o.Receiver('\r')
		case 's':
			o.Receiver(' ')
		case 't':
			o.Receiver('\t')
		default:
			o.Receiver(b)
		}
		return tokens.RET_FEED_MORE
	}
	if b == '\\' {
		o.slash = true
		return tokens.RET_FEED_MORE
	}
	if b == '\'' {
		return tokens.RET_TERM_OK
	}
	o.Receiver(b)
	return tokens.RET_FEED_MORE
}

func (o *StringS) AcceptZero() bool {
	return false
}
