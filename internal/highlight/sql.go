package highlight

import "strings"

// SQL, across the common dialects. Words ignore case. A quoted name ("x", `x`) is a name, not a
// string; a string doubles its quote to hold one, and an E'' string also takes backslash
// escapes. PostgreSQL's dollar-quoted strings, -- and /* */ comments, and $1, :name and @name
// parameters are read. A name after a dot is a column or table, never a keyword.

var (
	sqlKeywords = words(`ADD ALL ALTER ANALYZE AND ANY AS ASC AUTOINCREMENT AUTO_INCREMENT BEGIN
		BETWEEN BY CASCADE CASE CHECK COLLATE COLUMN COMMIT CONFLICT CONSTRAINT CREATE CROSS CURRENT
		DATABASE DECLARE DEFAULT DELETE DESC DISTINCT DO DROP EACH ELSE END ESCAPE EXCEPT EXECUTE
		EXISTS EXPLAIN FALSE FETCH FILTER FIRST FOLLOWING FOR FOREIGN FROM FULL FUNCTION GRANT GROUP
		HAVING IF ILIKE IN INDEX INNER INSERT INTERSECT INTO IS JOIN KEY LANGUAGE LATERAL LEFT LIKE
		LIMIT MATERIALIZED MERGE MATCHED NATURAL NEXT NOT NOTHING NULL NULLS OF OFFSET ON ONLY OR
		ORDER OUTER OVER PARTITION PRECEDING PRIMARY PROCEDURE RANGE RECURSIVE REFERENCES RENAME
		REPLACE RESTRICT RETURN RETURNING RETURNS REVOKE RIGHT ROLLBACK ROW ROWS SAVEPOINT SCHEMA
		SELECT SEQUENCE SET SOME TABLE TEMP TEMPORARY THEN TO TRANSACTION TRIGGER TRUE TRUNCATE
		UNBOUNDED UNION UNIQUE UPDATE USING VALUES VIEW WHEN WHERE WINDOW WITH WITHOUT`)
	sqlTypes = words(`ARRAY BIGINT BIGSERIAL BINARY BIT BLOB BOOL BOOLEAN BYTEA CHAR CHARACTER CIDR
		CLOB DATE DATETIME DECIMAL DOUBLE FLOAT FLOAT4 FLOAT8 INET INT INT2 INT4 INT8 INTEGER
		INTERVAL JSON JSONB MEDIUMINT MONEY NCHAR NUMERIC NVARCHAR PRECISION REAL SERIAL SMALLINT
		SMALLSERIAL TEXT TIME TIMESTAMP TIMESTAMPTZ TINYINT UUID VARBINARY VARCHAR VARYING XML ZONE`)
)

func scanSQL(o *out, s string, i int) {
	for i < len(s) && !o.stopped() {
		c := s[i]
		switch {
		case c == '-' && nextByte(s, i) == '-':
			i = o.tok(i, lineEnd(s, i), ClassComment)
		case c == '/' && nextByte(s, i) == '*':
			i = o.tok(i, closeEnd(s, i+2, "*/"), ClassComment)
		case c == '\'':
			i = o.tok(i, doubledQuoteEnd(s, i, backslashLiteral), ClassString)
		case c == '"' || c == '`':
			i = doubledQuoteEnd(s, i, backslashLiteral) // a quoted name
		case c == '$':
			i = sqlDollar(o, s, i)
		case (c == ':' || c == '@') && i+1 < len(s) && (isIdentStart(s[i+1]) || s[i+1] == '@'):
			if c == ':' && i > 0 && s[i-1] == ':' { // the second colon of a :: cast
				i = o.tok(i, i+1, ClassOperator)
				continue
			}
			i = o.tok(i, identEnd(s, i+2), ClassType)
		case isDigit(c) || c == '.' && isDigit(nextByte(s, i)):
			i = o.tok(i, numberEnd(s, i), ClassNumber)
		case isIdentStart(c):
			i = sqlWord(o, s, i)
		case cOperators[c] || c == ':':
			i = o.tok(i, i+1, ClassOperator)
		default:
			i++
		}
	}
}

// sqlWord classes the word at i, or the string it prefixes (E”, N”, B”, X”), and returns its
// end. A name after a dot is a column, table or function, never a keyword or type.
func sqlWord(o *out, s string, i int) int {
	e := identEnd(s, i)
	w := s[i:e]
	if e-i == 1 && e < len(s) && s[e] == '\'' && strings.IndexByte("EeNnBbXx", w[0]) >= 0 {
		bs := backslashLiteral
		if w[0]|0x20 == 'e' {
			bs = backslashEscapes
		}
		return o.tok(i, doubledQuoteEnd(s, e, bs), ClassString)
	}
	qualified := i > 0 && s[i-1] == '.'
	class := ClassPlain
	switch {
	case !qualified && lookupFold(sqlKeywords, w):
		class = ClassKeyword
	case !qualified && lookupFold(sqlTypes, w):
		class = ClassType
	case nextIs(s, e, '('):
		class = ClassFunction
	}
	return o.tok(i, e, class)
}

// sqlDollar classes the $1 parameter or $tag$ string at i and returns its end.
func sqlDollar(o *out, s string, i int) int {
	e := i + 1
	if e < len(s) && isDigit(s[e]) {
		return o.tok(i, digitsEnd(s, e), ClassType)
	}
	for e < len(s) && isASCIIIdentByte(s[e]) {
		e++
	}
	if e >= len(s) || s[e] != '$' {
		return e
	}
	tag := s[i : e+1]
	return o.tok(i, closeEnd(s, e+1, tag), ClassString)
}
