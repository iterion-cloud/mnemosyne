package main

import (
	"context"
	"log"
	"mnemosyne"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

func load(db mnemosyne.Store) (http.Handler, error) {
	file, err := os.Open(os.Getenv("AGENTS_FILE"))
	if err != nil {
		return nil, err
	}
	agents, err := mnemosyne.ParseAgents(file)
	file.Close()
	if err != nil {
		return nil, err
	}
	return (mnemosyne.Service{DB: db, Agents: agents}).Handler(), nil
}
func main() {
	path := os.Getenv("FDB_CLUSTER_FILE")
	if path == "" {
		log.Fatal("FDB_CLUSTER_FILE required")
	}
	db, err := mnemosyne.Open(path)
	if err != nil {
		log.Fatal("cannot initialize FoundationDB")
	}
	var handler atomic.Pointer[http.Handler]
	initial, err := load(db)
	if err != nil {
		log.Fatal("invalid or missing agent policy")
	}
	handler.Store(&initial)
	changes := make(chan os.Signal, 1)
	signal.Notify(changes, syscall.SIGHUP)
	go func() {
		for range changes {
			next, err := load(db)
			if err != nil {
				log.Print("agent policy reload failed; refusing traffic")
				handler.Store(nil)
				continue
			}
			handler.Store(&next)
			log.Print("agent policy updated")
		}
	}()
	dispatch := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := handler.Load()
		if h == nil {
			w.WriteHeader(503)
			return
		}
		(*h).ServeHTTP(w, r)
	})
	server := http.Server{Addr: ":8080", Handler: dispatch, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	drained := make(chan struct{})
	go func() {
		<-stop
		// Keep serving while the proxy drops this replica, then finish open requests.
		time.Sleep(5 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Print("requests cut at shutdown")
		}
		close(drained)
	}()
	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
	<-drained
}
