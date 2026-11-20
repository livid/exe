package vnc

import (
	"crypto/aes"
	"crypto/des"
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"math/big"
	"math/bits"
	"strings"
)

// The security types of RFB that the daemon can answer.
const (
	secNone = 1
	secVNC  = 2  // a password of eight characters, proved with DES
	secARD  = 30 // Apple Remote Desktop: a user name and a password, sent under a Diffie-Hellman key
)

// SignIn is a viewer's part of RFB's first two exchanges with a server: the versions, and the
// security type with what it asks for. It returns when the server has let the viewer in; what
// follows on conn is ClientInit.
//
// With a user name it takes Apple's sign-in where the server offers it. Otherwise it gives the
// password as plain VNC does, or nothing where nothing is asked.
//
// mac says the server is a Mac's own screen sharing, which names itself by a version of its
// own, 3.889.
func SignIn(conn io.ReadWriter, user, password string) (mac bool, err error) {
	banner := make([]byte, 12)
	if _, err := io.ReadFull(conn, banner); err != nil {
		return false, err
	}
	return string(banner) == "RFB 003.889\n", exchange(conn, banner, user, password)
}

func exchange(conn io.ReadWriter, banner []byte, user, password string) error {
	var major, minor int
	if n, _ := fmt.Sscanf(string(banner), "RFB %03d.%03d\n", &major, &minor); n != 2 {
		return refused("What answers there is not a VNC server.")
	}
	// 3.8 for everything from 3.8 up (Apple says 3.889), 3.7 and 3.3 for those two
	speak := 8
	if major == 3 && minor < 7 {
		speak = 3
	} else if major == 3 && minor == 7 {
		speak = 7
	}
	if _, err := fmt.Fprintf(conn, "RFB 003.%03d\n", speak); err != nil {
		return err
	}

	var offered []byte
	if speak == 3 { // the server picks
		var kind uint32
		if err := binary.Read(conn, binary.BigEndian, &kind); err != nil {
			return err
		}
		if kind == 0 {
			return refused("The computer refused the connection: %s", reason(conn))
		}
		offered = []byte{byte(kind)}
	} else {
		n := []byte{0}
		if _, err := io.ReadFull(conn, n); err != nil {
			return err
		}
		if n[0] == 0 {
			return refused("The computer refused the connection: %s", reason(conn))
		}
		offered = make([]byte, n[0])
		if _, err := io.ReadFull(conn, offered); err != nil {
			return err
		}
	}
	has := func(kind byte) bool { return strings.IndexByte(string(offered), kind) >= 0 }

	var kind byte
	switch {
	case user != "" && has(secARD):
		kind = secARD
	case has(secVNC) && (password != "" || !has(secNone)):
		kind = secVNC
	case has(secNone):
		kind = secNone
	case has(secARD):
		return refused("This computer asks for a user name and a password. Add them to the computer in the list.")
	default:
		return refused("This computer asks for a kind of sign-in that exe does not have (security types %v).", offered)
	}
	if kind == secVNC && password == "" {
		return refused("This computer asks for a password. Add it to the computer in the list.")
	}
	if speak != 3 {
		if _, err := conn.Write([]byte{kind}); err != nil {
			return err
		}
	}
	switch kind {
	case secARD:
		if err := ardAnswer(conn, user, password); err != nil {
			return err
		}
	case secVNC:
		challenge := make([]byte, 16)
		if _, err := io.ReadFull(conn, challenge); err != nil {
			return err
		}
		if _, err := conn.Write(vncAnswer(password, challenge)); err != nil {
			return err
		}
	case secNone:
		if speak != 8 { // before 3.8 nothing is said after None
			return nil
		}
	}
	var result uint32
	if err := binary.Read(conn, binary.BigEndian, &result); err != nil {
		return err
	}
	if result != 0 {
		if kind == secARD {
			return refused("The computer refused the user name or the password.")
		}
		return refused("The computer refused the password.")
	}
	return nil
}

// reason reads the words a server gives for a refusal.
func reason(conn io.Reader) string {
	var n uint32
	if err := binary.Read(conn, binary.BigEndian, &n); err != nil || n == 0 || n > 4096 {
		return "it gave no reason."
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(conn, b); err != nil {
		return "it gave no reason."
	}
	return strings.ToValidUTF8(string(b), "?")
}

// vncAnswer is plain VNC's proof of a password: the challenge's two blocks, each DES-encrypted
// with the password's first eight bytes, every byte of that key with its bits in reverse.
func vncAnswer(password string, challenge []byte) []byte {
	key := make([]byte, 8)
	copy(key, password)
	for i := range key {
		key[i] = bits.Reverse8(key[i])
	}
	block, _ := des.NewCipher(key) // eight bytes are always a key
	out := make([]byte, 16)
	block.Encrypt(out[:8], challenge[:8])
	block.Encrypt(out[8:], challenge[8:16])
	return out
}

// ardAnswer is Apple Remote Desktop's sign-in (security type 30). The server sends a
// Diffie-Hellman generator, prime and public key. The viewer answers with its own public key
// and 128 bytes, the user name and the password in 64 each (the text, a zero byte, and
// anything after it), encrypted block by block with AES-128 under the MD5 of the shared secret.
func ardAnswer(conn io.ReadWriter, user, password string) error {
	head := make([]byte, 4)
	if _, err := io.ReadFull(conn, head); err != nil {
		return err
	}
	gen := new(big.Int).SetUint64(uint64(binary.BigEndian.Uint16(head)))
	size := int(binary.BigEndian.Uint16(head[2:]))
	if size < 16 || size > 1024 {
		return refused("The computer's sign-in could not be read.")
	}
	rest := make([]byte, 2*size)
	if _, err := io.ReadFull(conn, rest); err != nil {
		return err
	}
	prime := new(big.Int).SetBytes(rest[:size])
	theirs := new(big.Int).SetBytes(rest[size:])
	if prime.Sign() == 0 {
		return refused("The computer's sign-in could not be read.")
	}
	secret := make([]byte, size)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	mine := new(big.Int).SetBytes(secret)
	public := new(big.Int).Exp(gen, mine, prime)
	shared := new(big.Int).Exp(theirs, mine, prime)
	key := md5.Sum(shared.FillBytes(make([]byte, size)))

	plain := make([]byte, 128)
	if _, err := rand.Read(plain); err != nil {
		return err
	}
	put := func(at []byte, text string) {
		if len(text) > 63 {
			text = text[:63]
		}
		copy(at, text)
		at[len(text)] = 0
	}
	put(plain[:64], user)
	put(plain[64:], password)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return err
	}
	for i := 0; i < len(plain); i += aes.BlockSize {
		block.Encrypt(plain[i:i+aes.BlockSize], plain[i:i+aes.BlockSize])
	}
	_, err = conn.Write(append(plain, public.FillBytes(make([]byte, size))...))
	return err
}

// Greet is a server's part of the same two exchanges, said to a viewer that the daemon stands
// in front of: version 3.8 and no password. With a failure it says instead why there will be no
// session, in the words RFB has for a refusal, which a viewer shows.
func Greet(viewer io.ReadWriter, failure error) error {
	if _, err := io.WriteString(viewer, "RFB 003.008\n"); err != nil {
		return err
	}
	version := make([]byte, 12)
	if _, err := io.ReadFull(viewer, version); err != nil {
		return err
	}
	if failure != nil {
		why := failure.Error()
		msg := make([]byte, 5, 5+len(why))
		binary.BigEndian.PutUint32(msg[1:], uint32(len(why)))
		_, err := viewer.Write(append(msg, why...))
		return err
	}
	if string(version) != "RFB 003.008\n" {
		return fmt.Errorf("vnc: the viewer speaks %q", version)
	}
	if _, err := viewer.Write([]byte{1, secNone}); err != nil {
		return err
	}
	choice := []byte{0}
	if _, err := io.ReadFull(viewer, choice); err != nil {
		return err
	}
	if choice[0] != secNone {
		return fmt.Errorf("vnc: the viewer chose security type %d", choice[0])
	}
	_, err := viewer.Write([]byte{0, 0, 0, 0})
	return err
}
