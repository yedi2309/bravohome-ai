package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ardanlabs/conf/v3"
)

// EnvFileVar indica la ruta del fichero .env.
const EnvFileVar = Prefix + "_ENV_FILE"

// fileSuffix marca una variable cuyo valor es la ruta de un fichero de secreto.
const fileSuffix = "_FILE"

// maxSecretFileBytes acota los ficheros _FILE (un secreto no ocupa más).
const maxSecretFileBytes = 64 << 10

// Load carga, valida y devuelve la configuración. Si se pide --help o
// --version imprime el texto y devuelve ErrHelp. Un error de validación
// (por ejemplo, pepper de menos de 32 bytes) debe impedir el arranque.
func Load(build string) (*Config, error) {
	if err := loadDotEnv(); err != nil {
		return nil, err
	}
	if err := expandFileSecrets(); err != nil {
		return nil, err
	}
	cfg := &Config{Version: conf.Version{Build: build, Desc: "BravoHome"}}
	help, err := conf.Parse(Prefix, cfg)
	if err != nil {
		if errors.Is(err, conf.ErrHelpWanted) || errors.Is(err, conf.ErrVersionWanted) {
			_, _ = fmt.Fprintln(os.Stdout, help)
			return nil, ErrHelp
		}
		return nil, fmt.Errorf("config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// loadDotEnv carga BRAVOHOME_ENV_FILE (./.env por defecto). Un fichero
// inexistente no es error. Nunca sobrescribe variables ya definidas.
func loadDotEnv() error {
	path := os.Getenv(EnvFileVar)
	explicit := path != ""
	if !explicit {
		path = ".env"
	}
	f, err := os.Open(path) //nolint:gosec // la ruta la decide el operador.
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !explicit {
			return nil
		}
		return fmt.Errorf("config: %s: %w", EnvFileVar, err)
	}
	defer func() { _ = f.Close() }()
	vars, err := parseDotEnv(bufio.NewScanner(f))
	if err != nil {
		return fmt.Errorf("config: %s: %w", path, err)
	}
	for k, v := range vars {
		if _, set := os.LookupEnv(k); set {
			continue
		}
		if err := os.Setenv(k, v); err != nil {
			return fmt.Errorf("config: setenv %s: %w", k, err)
		}
	}
	return nil
}

// parseDotEnv lee líneas KEY=VALUE. Admite comentarios (#), "export ",
// comillas simples o dobles y comentarios al final de valores sin comillas.
func parseDotEnv(sc *bufio.Scanner) (map[string]string, error) {
	vars := make(map[string]string)
	line := 0
	for sc.Scan() {
		line++
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		s = strings.TrimPrefix(s, "export ")
		k, v, ok := strings.Cut(s, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" || strings.ContainsAny(k, " \t") {
			return nil, fmt.Errorf("line %d: expected KEY=VALUE", line)
		}
		v = strings.TrimSpace(v)
		switch {
		case len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0]:
			v = v[1 : len(v)-1]
		default:
			if i := strings.Index(v, " #"); i >= 0 {
				v = strings.TrimSpace(v[:i])
			}
		}
		vars[k] = v
	}
	return vars, sc.Err()
}

// expandFileSecrets sustituye cada BRAVOHOME_<NOMBRE>_FILE por el contenido
// del fichero en BRAVOHOME_<NOMBRE> (con precedencia sobre la variable plana).
// Se elimina el salto de línea final que añaden los editores.
func expandFileSecrets() error {
	for _, kv := range os.Environ() {
		k, path, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(k, Prefix+"_") || !strings.HasSuffix(k, fileSuffix) || k == EnvFileVar || path == "" {
			continue
		}
		target := strings.TrimSuffix(k, fileSuffix)
		b, err := readSecretFile(path)
		if err != nil {
			return fmt.Errorf("config: %s: %w", k, err)
		}
		if err := os.Setenv(target, strings.TrimRight(string(b), "\r\n")); err != nil {
			return fmt.Errorf("config: setenv %s: %w", target, err)
		}
	}
	return nil
}

func readSecretFile(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // la ruta la decide el operador.
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxSecretFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxSecretFileBytes {
		return nil, errors.New("secret file too large")
	}
	return b, nil
}
