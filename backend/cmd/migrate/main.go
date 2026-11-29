// Command migrate manages the database schema and one-off production hardening.
//
//	go run ./cmd/migrate status
//	go run ./cmd/migrate up
//	go run ./cmd/migrate baseline          (database built by hand: record files as applied without running them)
//	go run ./cmd/migrate harden-production [-force]
//	go run ./cmd/migrate encrypt-legacy-pii [-apply]   (dry-run unless -apply; see docs/ops/RUNBOOK.md)
//	go run ./cmd/migrate purge-attendance-evidence [-apply]   (dry-run unless -apply; see docs/ops/ATTENDANCE_PRIVACY.md)
//
// DATABASE_URL is required; there is deliberately no default so a command never lands on the wrong database.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"time"

	_ "github.com/lib/pq"
	"sistem-payroll/backend/internal/infrastructure/dbmigrate"
	"sistem-payroll/backend/internal/infrastructure/evidencepurge"
	"sistem-payroll/backend/internal/infrastructure/hardening"
	"sistem-payroll/backend/internal/infrastructure/piimigrate"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	dir := fs.String("dir", "migrations", "folder berisi berkas migrasi .sql")
	apply := fs.Bool("apply", false, "encrypt-legacy-pii: tulis perubahan (bawaan: hanya laporan)")
	force := fs.Bool("force", false, "harden-production: tetap jalan walau tidak ada pengguna aktif lain")
	_ = fs.Parse(os.Args[2:])

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		fatal("DATABASE_URL wajib diisi")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		fatal("gagal membuka database: %v", err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		fatal("database tidak dapat dihubungi: %v", err)
	}

	switch cmd {
	case "status":
		files := mustLoad(*dir)
		st, err := dbmigrate.Statuses(ctx, db, files)
		check(err)
		bad := false
		for _, s := range st {
			fmt.Printf("%-40s %s\n", s.Version, s.State)
			bad = bad || s.State == "changed" || s.State == "missing"
		}
		if bad {
			os.Exit(1)
		}
	case "up":
		ran, err := dbmigrate.Up(ctx, db, mustLoad(*dir))
		check(err)
		fmt.Printf("%d migrasi diterapkan\n", len(ran))
		for _, v := range ran {
			fmt.Println("  +", v)
		}
	case "baseline":
		marked, err := dbmigrate.Baseline(ctx, db, mustLoad(*dir))
		check(err)
		fmt.Printf("%d migrasi ditandai sudah diterapkan (tidak dijalankan)\n", len(marked))
	case "harden-production":
		disabled, err := hardening.DisableDemoAccounts(ctx, db, *force)
		check(err)
		fmt.Printf("%d akun demo dinonaktifkan dan sesinya dicabut\n", len(disabled))
		for _, e := range disabled {
			fmt.Println("  -", e)
		}
		weak, err := hardening.FindWeakPasswordUsers(ctx, db)
		check(err)
		for _, u := range weak {
			fmt.Printf("PERINGATAN: %s masih aktif dengan kata sandi lemah; reset kata sandinya\n", u.Email)
		}
		if len(weak) > 0 {
			os.Exit(1)
		}
	case "encrypt-legacy-pii":
		results, err := piimigrate.Run(ctx, db, piimigrate.Options{Apply: *apply, Production: os.Getenv("APP_ENV") == "production"})
		check(err)
		pending := 0
		for _, r := range results {
			fmt.Printf("%-20s %-16s plaintext=%d terenkripsi=%d tak-terbaca-kunci-ini=%d\n", r.Table, r.Column, r.Plaintext, r.Encrypted, r.Undecryptable)
			pending += r.Plaintext
		}
		switch {
		case *apply:
			fmt.Printf("%d nilai dienkripsi\n", pending)
		default:
			fmt.Printf("DRY-RUN: %d nilai akan dienkripsi; jalankan lagi dengan -apply setelah mencadangkan database\n", pending)
		}
	case "purge-attendance-evidence":
		dirPath := os.Getenv("ATTENDANCE_STORAGE_DIR")
		if dirPath == "" {
			dirPath = "storage/attendance"
		}
		results, err := evidencepurge.Run(ctx, db, evidencepurge.Options{Apply: *apply, StorageDir: dirPath})
		check(err)
		events, selfies := 0, 0
		for _, r := range results {
			fmt.Printf("%s masa-simpan=%d hari bukti-absen=%d selfie=%d berkas-dihapus=%d\n", r.CompanyID, r.RetentionDays, r.Events, r.Selfies, r.FilesRemoved)
			events += r.Events
			selfies += r.Selfies
		}
		if *apply {
			fmt.Printf("%d bukti absen dikosongkan, %d selfie dihapus\n", events, selfies)
		} else {
			fmt.Printf("DRY-RUN: %d bukti absen dan %d selfie akan dihapus; jalankan lagi dengan --apply\n", events, selfies)
		}
	default:
		usage()
	}
}

func mustLoad(dir string) []dbmigrate.File {
	files, err := dbmigrate.Load(dir)
	check(err)
	if len(files) == 0 {
		fatal("tidak ada berkas .sql di %s (jalankan dari folder backend atau pakai -dir)", dir)
	}
	return files
}

func check(err error) {
	if err != nil {
		fatal("%v", err)
	}
}

func fatal(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "GALAT: "+format+"\n", a...)
	os.Exit(1)
}

func usage() {
	fmt.Fprintln(os.Stderr, "pemakaian: migrate <status|up|baseline|harden-production|encrypt-legacy-pii|purge-attendance-evidence> [-dir migrations] [-force] [-apply]")
	os.Exit(2)
}
