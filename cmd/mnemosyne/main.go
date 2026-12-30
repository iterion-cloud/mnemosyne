package main

import (
	"context"
	"fmt"
	"log"
	"mnemosyne"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--help" || os.Args[1] == "help") {
		fmt.Println(mnemosyne.AdminUsage)
		return
	}
	path := os.Getenv("FDB_CLUSTER_FILE")
	if path == "" {
		log.Fatal("FDB_CLUSTER_FILE required")
	}
	db, err := mnemosyne.Open(path)
	if err != nil {
		log.Fatal("cannot initialize FoundationDB")
	}
	if len(os.Args) > 1 {
		if err := mnemosyne.RunAdmin(db, os.Args[1:], os.Stdin); err != nil {
			log.Fatal(err)
		}
		fmt.Println("OK")
		return
	}
	// Never import a mounted file on startup. A stale copy must not resurrect access.
	dispatch := mnemosyne.Service{DB: db}.Handler()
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
