package fleetrpc

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"log"
	"net"
	"net/rpc"
	"net/rpc/jsonrpc"

	"device-fleet-console/internal/store"
)

type FleetService struct {
	db *sql.DB
}

type RotateArgs struct {
	Model string
}

type RotateReply struct {
	Rotated int
	Keys    map[string]string
}

type target struct {
	id     int64
	serial string
}

func (f *FleetService) RotateKeys(args *RotateArgs, reply *RotateReply) error {
	rows, err := f.db.Query(`SELECT id, serial FROM devices WHERE status = 'active' AND (? = '' OR model = ?) ORDER BY serial`, args.Model, args.Model)
	if err != nil {
		return err
	}
	targets := []target{}
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.id, &t.serial); err != nil {
			rows.Close()
			return err
		}
		targets = append(targets, t)
	}
	rows.Close()

	reply.Keys = map[string]string{}
	rotatedAt := store.Now()
	for _, t := range targets {
		key := newEnrollmentKey()
		if _, err := f.db.Exec(`UPDATE devices SET enrollment_key_hash = ?, key_rotated_at = ? WHERE id = ?`, store.HashKey(key), rotatedAt, t.id); err != nil {
			return err
		}
		reply.Keys[t.serial] = key
	}
	reply.Rotated = len(targets)
	return nil
}

func newEnrollmentKey() string {
	buf := make([]byte, 24)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func ListenAndServe(db *sql.DB, addr string) error {
	server := rpc.NewServer()
	if err := server.RegisterName("Fleet", &FleetService{db: db}); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Printf("fleet provisioning rpc listening on %s", addr)
	for {
		conn, err := listener.Accept()
		if err != nil {
			continue
		}
		go server.ServeCodec(jsonrpc.NewServerCodec(conn))
	}
}
