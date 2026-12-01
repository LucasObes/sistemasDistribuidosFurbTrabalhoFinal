package engine

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"strings"
	"time"
)

// Random: motor "de mentira" para desenvolvimento local.
type Random struct{ InfectedRate float64 }

func (r *Random) Name() string { return fmt.Sprintf("random(infectedRate=%.2f)", r.InfectedRate) }

func (r *Random) Scan(_ context.Context, file io.Reader) (Verdict, error) {
	if _, err := io.Copy(io.Discard, file); err != nil {
		return Verdict{}, err
	}

	if rand.Float64() < r.InfectedRate {
		return Verdict{Infected: true, Detail: "Random.Test.Virus (sorteado)"}, nil
	}

	return Verdict{}, nil
}

// Eicar detecta a string de teste padrão da indústria antivírus.
type Eicar struct{}

var eicarSignature = []byte(`EICAR-STANDARD-ANTIVIRUS-TEST-FILE`)

func (e *Eicar) Name() string { return "eicar" }

func (e *Eicar) Scan(_ context.Context, file io.Reader) (Verdict, error) {
	data, err := io.ReadAll(file)

	if err != nil {
		return Verdict{}, err
	}

	if bytes.Contains(data, eicarSignature) {
		return Verdict{Infected: true, Detail: "Eicar-Test-Signature"}, nil
	}

	return Verdict{}, nil
}

// ClamAV fala o protocolo INSTREAM do clamd.
type ClamAV struct{ Addr string }

func (c *ClamAV) Name() string { return "clamav(" + c.Addr + ")" }

func (c *ClamAV) Scan(ctx context.Context, file io.Reader) (Verdict, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", c.Addr)

	if err != nil {
		return Verdict{}, err
	}

	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	if _, err := conn.Write([]byte("zINSTREAM\x00")); err != nil {
		return Verdict{}, err
	}

	buf := make([]byte, 64*1024)
	size := make([]byte, 4)

	for {
		n, rerr := file.Read(buf)

		if n > 0 {
			binary.BigEndian.PutUint32(size, uint32(n))

			if _, err := conn.Write(append(size, buf[:n]...)); err != nil {
				return Verdict{}, err
			}
		}

		if rerr == io.EOF {
			break
		}

		if rerr != nil {
			return Verdict{}, rerr
		}
	}

	if _, err := conn.Write([]byte{0, 0, 0, 0}); err != nil {
		return Verdict{}, err
	}

	reply, err := io.ReadAll(conn)

	if err != nil {
		return Verdict{}, err
	}

	answer := strings.TrimRight(string(reply), "\x00\n")

	switch {
	case strings.HasSuffix(answer, "OK"):
		return Verdict{}, nil
	case strings.HasSuffix(answer, "FOUND"):
		return Verdict{Infected: true, Detail: strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(answer, "FOUND"), "stream:"))}, nil
	default:
		return Verdict{}, errors.New("clamd: " + answer)
	}
}

// Unstable é um decorator que simula uma dependência lenta e instável (R5).
// Cada análise demora LatencyMS ± um valor sorteado até JitterMS, como um antivírus real,
// em que arquivos diferentes levam tempos diferentes.
type Unstable struct {
	Inner     Engine
	LatencyMS int
	JitterMS  int
	FailRate  float64
}

func (u *Unstable) Name() string {
	return fmt.Sprintf("%s +latency=%d±%dms +failRate=%.2f", u.Inner.Name(), u.LatencyMS, u.JitterMS, u.FailRate)
}

// Delay sorteia o tempo desta análise, uniforme entre LatencyMS-JitterMS e LatencyMS+JitterMS (mínimo 0).
func (u *Unstable) Delay() time.Duration {
	ms := u.LatencyMS

	if u.JitterMS > 0 {
		ms += rand.IntN(2*u.JitterMS+1) - u.JitterMS
	}

	return time.Duration(max(ms, 0)) * time.Millisecond
}

func (u *Unstable) Scan(ctx context.Context, file io.Reader) (Verdict, error) {
	select {
	case <-ctx.Done():
		return Verdict{}, ctx.Err()
	case <-time.After(u.Delay()):
	}

	if rand.Float64() < u.FailRate {
		return Verdict{}, errors.New("antivirus indisponível (falha simulada)")
	}

	return u.Inner.Scan(ctx, file)
}
