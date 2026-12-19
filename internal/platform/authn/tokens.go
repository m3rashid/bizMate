package authn

import "github.com/golang-jwt/jwt/v5"

// SignClaims mints an HS256 JWT.
func SignClaims(claims jwt.Claims, secret []byte) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}

// ParseClaims verifies an HS256 JWT into dst. The algorithm is pinned here, so no caller can accept
// alg=none or another family even if it forgets to check the method itself.
func ParseClaims(token string, secret []byte, dst jwt.Claims, options ...jwt.ParserOption) error {
	options = append([]jwt.ParserOption{jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()})}, options...)
	parsed, err := jwt.ParseWithClaims(token, dst, func(*jwt.Token) (any, error) {
		return secret, nil
	}, options...)
	if err != nil {
		return err
	}
	if !parsed.Valid {
		return jwt.ErrTokenInvalidClaims
	}
	return nil
}
