// Package treasury mengimplementasikan domain, port, dan use case pembayaran hutang pemasok
// (Accounts Payable Payment / Supplier Disbursement) pada modul finance HOSIM-GO.
//
// Core package ini steril dari framework HTTP, ORM, dan implementasi internal modul lain
// (procurement, accounting, audit, database). Integrasi lintas-modul ditempatkan di
// sub-package adapter, persistence, dan transport/http.
package treasury
