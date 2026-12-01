package json

const (
	bracketOpen    = '['
	bracketClose   = ']'
	parenOpen      = '('
	parenClose     = ')'
	curlyOpen      = '{'
	curlyClose     = '}'
	comma          = ','
	dot            = '.'
	colon          = ':'
	backTick       = '`'
	singleQuote    = '\''
	doubleQuote    = '"'
	emptyString    = ""
	whiteSpace     = ' '
	plus           = '+'
	minus          = '-'
	aesterisk      = '*'
	bang           = '!'
	question       = '?'
	newLine        = '\n'
	tab            = '\t'
	carriageReturn = '\r'
	formFeed       = '\f'
	backSpace      = '\b'
	slash          = '/'
	backSlash      = '\\'
	underScore     = '_'
	dollarSign     = '$'
	atSign         = '@'
	andSign        = '&'
	orSign         = '|'
)

var (
	trueLiteral  = []byte("true")
	falseLiteral = []byte("false")
	nullLiteral  = []byte("null")
)

type ValueType int

const (
	NotExist ValueType = iota
	String
	Number
	Float
	Object
	Array
	Boolean
	Null
	Unknown
)

// @ requires v >= NotExist && v <= Unknown
// @ ensures  v == NotExist ==> result == "not-exist"
// @ ensures  v == String ==> result == "string"
// @ ensures  v == Number ==> result == "number"
// @ ensures  v == Object ==> result == "object"
// @ ensures  v == Array ==> result == "array"
// @ ensures  v == Boolean ==> result == "boolean"
// @ ensures  v == Null ==> result == "null"
// @ ensures  v != NotExist && v != String && v != Number && v != Object && v != Array && v != Boolean && v != Null ==> result == "unknown"
func (v ValueType) String() string {
	switch v {
	case NotExist:
		return "not-exist"
	case String:
		return "string"
	case Number:
		return "number"
	case Object:
		return "object"
	case Array:
		return "array"
	case Boolean:
		return "boolean"
	case Null:
		return "null"
	default:
		return "unknown"
	}
}
