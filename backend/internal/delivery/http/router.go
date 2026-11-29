package http

import (
	"context"
	"log/slog"
	"net/http"
	"sistem-payroll/backend/internal/domain/rbac"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

const readyPingTimeout = 2 * time.Second

func (s *Server) SetupRouter() http.Handler {
	r := chi.NewRouter()

	// Global Middlewares
	r.Use(middleware.RequestID)
	r.Use(clientIPMiddleware(s.TrustedProxies))
	r.Use(securityHeaders)
	r.Use(accessLog)
	r.Use(recoverer)
	r.Use(limitBody)

	// CORS origins come from CORS_ALLOWED_ORIGINS (localhost defaults outside production only)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   s.CORSOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "X-Requested-With", "X-Client"},
		ExposedHeaders:   []string{"Link", "Content-Disposition", "X-Total-Count"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// /health is liveness (process is up); /ready also needs the database. Neither reveals internals.
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyPingTimeout)
		defer cancel()
		if err := s.DB.PingContext(ctx); err != nil {
			slog.Error("readiness check failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	// Public Routes
	r.Route("/api/auth", func(r chi.Router) {
		r.Post("/login", s.HandleLogin)
	})

	// Protected Routes
	r.Group(func(r chi.Router) {
		r.Use(s.AuthMiddleware)
		r.Use(s.LoadPrincipal)
		r.Use(s.requirePasswordChange)

		r.Get("/api/auth/me", s.HandleGetMe)
		r.Post("/api/auth/logout", s.HandleLogout)
		r.Post("/api/account/password", s.HandleChangePassword)
		r.Get("/api/notifications", s.HandleListNotifications)
		r.Get("/api/requests/{kind}/{id}", s.HandleGetRequest)
		r.Get("/api/requests/leave/{id}/attachment", s.HandleLeaveAttachment)
		r.Get("/api/company", s.HandleCompanyName)
		r.Get("/api/menus", s.HandleDisabledMenus)
		r.Post("/api/notifications/read-all", s.HandleReadAllNotifications)
		r.Post("/api/notifications/{id}/read", s.HandleReadNotification)

		// Admin Routes (HR, Finance, Super Admin)
		r.Route("/api/admin", func(r chi.Router) {
			need := RequirePermission

			r.With(need(rbac.EmployeesView)).Get("/employees", s.HandleListEmployees)
			r.With(need(rbac.EmployeesView)).Get("/people", s.HandleListPeople)
			r.With(need(rbac.EmployeesView)).Get("/people/{ext}", s.HandleGetPerson)
			r.With(need(rbac.EmployeesView)).Get("/people/{ext}/profile", s.HandleGetProfile)
			r.With(need(rbac.EmployeesManage)).Put("/people/{ext}/profile", s.HandleUpdateProfile)
			r.Get("/custom-fields", s.HandleListCustomFields)
			r.With(need(rbac.FieldsManage)).Get("/custom-entities", s.HandleCustomEntities)
			r.Get("/custom-values/{entity}/{id}", s.HandleGetCustomValues)
			r.Put("/custom-values/{entity}/{id}", s.HandlePutCustomValues)
			r.With(need(rbac.FieldsManage)).Post("/custom-fields", s.HandleCreateCustomField)
			r.With(need(rbac.FieldsManage)).Put("/custom-fields/{id}", s.HandleUpdateCustomField)
			r.With(need(rbac.EmployeesManage)).Post("/people", s.HandleCreatePerson)
			r.With(need(rbac.EmployeesManage)).Put("/people/{ext}", s.HandleUpdatePerson)

			r.With(need(rbac.OrganizationView)).Get("/organization/{kind}/{id}", s.HandleOrgDetail)
			r.With(need(rbac.OrganizationView)).Get("/departments", s.HandleListDepartments)
			r.With(need(rbac.OrganizationManage)).Post("/departments", s.HandleCreateDepartment)
			r.With(need(rbac.OrganizationManage)).Put("/departments/{id}", s.HandleUpdateDepartment)
			r.With(need(rbac.OrganizationView)).Get("/offices", s.HandleListOffices)
			r.With(need(rbac.OrganizationManage)).Post("/offices", s.HandleCreateOffice)
			r.With(need(rbac.OrganizationManage)).Put("/offices/{id}", s.HandleUpdateOffice)
			r.With(need(rbac.PayrollSimulate)).Post("/payroll/simulate", s.HandleSimulatePayroll)
			r.With(need(rbac.PayrollView)).Get("/payroll/periods", s.HandleListPeriods)
			r.With(need(rbac.PayrollView)).Get("/payroll/periods/{id}/items", s.HandleGetPeriodItems)
			r.With(need(rbac.PayrollView)).Get("/payroll/periods/{id}/items/{itemId}", s.HandleGetPeriodItem)
			r.With(need(rbac.KpiView)).Get("/kpi/cycles", s.HandleListKpiCycles)
			r.With(need(rbac.KpiManage)).Post("/kpi/cycles", s.HandleCreateKpiCycle)
			r.With(uuidID, need(rbac.KpiView)).Get("/kpi/cycles/{id}", s.HandleGetKpiCycle)
			r.With(uuidID, need(rbac.KpiManage)).Post("/kpi/cycles/{id}/assign", s.HandleAssignKpi)
			r.With(uuidID, need(rbac.KpiManage)).Post("/kpi/cycles/{id}/advance", s.HandleAdvanceKpiCycle)
			r.With(uuidID, need(rbac.KpiManage)).Post("/kpi/cycles/{id}/finalize", s.HandleFinalizeKpiCycle)
			r.With(need(rbac.KpiView)).Get("/kpi/templates", s.HandleListKpiTemplates)
			r.With(need(rbac.KpiManage)).Post("/kpi/templates", s.HandleCreateKpiTemplate)
			r.With(need(rbac.KpiView)).Get("/kpi/settings", s.HandleKpiSettings)
			r.With(need(rbac.KpiManage)).Put("/kpi/settings/scales", s.HandleSetKpiScales)
			r.With(need(rbac.KpiManage)).Put("/kpi/settings/penalties", s.HandleSetKpiPenalties)
			r.With(uuidID).Get("/kpi/assignments/{id}", s.HandleGetKpiAssignment)
			r.With(uuidID).Put("/kpi/assignments/{id}/self", s.HandleKpiSelfScore)
			r.With(uuidID).Put("/kpi/assignments/{id}/review", s.HandleKpiReviewScore)
			r.With(uuidID, need(rbac.KpiManage)).Post("/kpi/assignments/{id}/calibrate", s.HandleCalibrateKpi)

			r.With(need(rbac.EmployeesSync)).Post("/sync/upload", s.HandleSyncUpload)
			r.With(need(rbac.EmployeesSync)).Post("/sync/confirm", s.HandleSyncConfirm)
			r.With(need(rbac.PayrollManage)).Post("/payroll/periods", s.HandleCreatePeriod)
			r.With(need(rbac.PayrollView)).Get("/payroll/periods/{id}/changes", s.HandlePeriodChanges)
			r.With(need(rbac.PayrollView)).Get("/payroll/periods/{id}/adjustments", s.HandleListAdjustments)
			r.With(need(rbac.PayrollInputs)).Post("/payroll/periods/{id}/adjustments", s.HandleCreateAdjustment)
			r.With(need(rbac.PayrollInputs)).Post("/payroll/periods/{id}/adjustments/{adjId}/cancel", s.HandleCancelAdjustment)
			r.With(need(rbac.PayrollInputs)).Post("/payroll/periods/{id}/sync-inputs", s.HandleSyncPeriodInputs)
			r.With(need(rbac.PayrollView)).Get("/payroll/periods/{id}/inputs", s.HandleListPeriodInputs)
			r.With(need(rbac.PayrollInputs)).Post("/payroll/periods/{id}/inputs", s.HandleAddPeriodInput)
			r.With(need(rbac.PayrollInputs)).Delete("/payroll/periods/{id}/inputs/{inputId}", s.HandleDeletePeriodInput)
			r.With(need(rbac.PayrollPay)).Post("/payroll/periods/{id}/paid", s.HandleMarkPaid)
			r.With(need(rbac.PayrollManage)).Post("/payroll/periods/{id}/calculate", s.HandleCalculatePayroll)
			r.With(need(rbac.PayrollReview)).Post("/payroll/periods/{id}/review", s.HandleReviewPeriod)
			r.With(need(rbac.PayrollLock)).Post("/payroll/periods/{id}/lock", s.HandleLockPeriod)

			r.With(need(rbac.PayrollApprove)).Post("/payroll/periods/{id}/approve", s.HandleApprovePeriod)
			r.With(need(rbac.PayrollApprove)).Post("/payroll/periods/{id}/return", s.HandleReturnPeriod)

			r.With(need(rbac.PayrollExport)).Get("/payroll/periods/{id}/export-bank", s.HandleExportBankCSV)
			r.With(need(rbac.PayrollExport)).Get("/payroll/periods/{id}/export-journal", s.HandleExportJournalCSV)

			r.With(need(rbac.SettingsView)).Get("/settings", s.HandleGetSettings)
			r.With(need(rbac.SettingsManage)).Put("/settings", s.HandleUpdateSettings)
			r.With(need(rbac.SettingsView)).Get("/tax-rules", s.HandleGetTaxRules)
			r.With(need(rbac.TaxRulesManage)).Post("/tax-rules/{kind}", s.HandleAddTaxRuleVersion)

			r.With(need(rbac.RecruitmentView)).Get("/recruitment/requisitions", s.HandleListRequisitions)
			r.With(need(rbac.RecruitmentManage)).Post("/recruitment/requisitions", s.HandleCreateRequisition)
			r.With(need(rbac.RecruitmentView)).Post("/recruitment/requisitions/{id}/move", s.HandleMoveRequisition)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/postings", s.HandleListPostings)
			r.With(need(rbac.RecruitmentManage)).Post("/recruitment/postings", s.HandleCreatePosting)
			r.With(need(rbac.RecruitmentManage)).Post("/recruitment/postings/{id}/close", s.HandleClosePosting)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/candidates", s.HandleListCandidates)
			r.With(need(rbac.RecruitmentManage)).Post("/recruitment/candidates", s.HandleCreateCandidate)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/candidates/{id}", s.HandleGetCandidate)
			r.With(need(rbac.RecruitmentManage)).Put("/recruitment/candidates/{id}", s.HandleUpdateCandidate)
			r.With(need(rbac.RecruitmentManage)).Post("/recruitment/candidates/{id}/documents", s.HandleUploadCandidateDocument)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/candidates/{id}/documents/{docId}", s.HandleDownloadCandidateDocument)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/applications", s.HandleListApplications)
			r.With(need(rbac.RecruitmentManage)).Post("/recruitment/applications", s.HandleCreateApplication)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/applications/{id}", s.HandleGetApplication)
			r.With(need(rbac.RecruitmentView)).Post("/recruitment/applications/{id}/move", s.HandleMoveApplication)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/stage-rules", s.HandleListStageRules)
			r.With(need(rbac.SettingsManage)).Put("/recruitment/stage-rules/{stage}", s.HandlePutStageRule)
			r.With(need(rbac.SettingsManage)).Post("/recruitment/stages", s.HandleCreateStage)
			r.With(need(rbac.SettingsManage)).Put("/recruitment/stages/order", s.HandleReorderStages)
			r.With(need(rbac.SettingsManage)).Put("/recruitment/stages/{stage}", s.HandleUpdateStage)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/interviews", s.HandleListInterviews)
			r.With(need(rbac.RecruitmentManage)).Post("/recruitment/interviews", s.HandleCreateInterview)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/interviews/{id}", s.HandleGetInterview)
			r.With(need(rbac.RecruitmentManage)).Put("/recruitment/interviews/{id}/score", s.HandleScoreInterview)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/interviewers", s.HandleInterviewers)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/criteria", s.HandleListCriteria)
			r.With(need(rbac.RecruitmentManage)).Post("/recruitment/criteria", s.HandleCreateCriterion)
			r.With(need(rbac.RecruitmentManage)).Put("/recruitment/criteria/{id}", s.HandleUpdateCriterion)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/offers", s.HandleListOffers)
			r.With(need(rbac.RecruitmentManage)).Post("/recruitment/offers", s.HandleCreateOffer)
			r.With(need(rbac.RecruitmentView)).Post("/recruitment/offers/{id}/move", s.HandleMoveOffer)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/workflows", s.HandleListWorkflows)
			r.With(need(rbac.SettingsManage)).Post("/recruitment/workflows", s.HandleCreateWorkflow)
			r.With(need(rbac.SettingsManage)).Put("/recruitment/workflows/{id}", s.HandleUpdateWorkflow)
			r.With(need(rbac.SettingsManage)).Get("/recruitment/approver-options", s.HandleApproverOptions)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/approvals/{kind}/{id}", s.HandleGetApproval)
			r.With(need(rbac.RecruitmentView)).Post("/recruitment/approvals/{kind}/{id}/decide", s.HandleDecideApproval)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/offers/{id}", s.HandleGetOffer)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/offers/{id}/letter", s.HandleOfferLetter)
			r.With(need(rbac.TemplatesView)).Get("/templates", s.HandleListTemplates)
			r.With(need(rbac.TemplatesView)).Get("/templates/people", s.HandleTemplatePeople)
			r.With(need(rbac.TemplatesView)).Get("/templates/{kind}", s.HandleGetTemplate)
			r.With(need(rbac.TemplatesView)).Get("/templates/{kind}/sample-docx", s.HandleDownloadSampleDocx)
			r.With(need(rbac.TemplatesManage)).Post("/templates/{kind}/parse-docx", s.HandleParseDocxTemplate)
			r.With(need(rbac.TemplatesView)).Post("/templates/{kind}/preview", s.HandlePreviewTemplate)
			r.With(need(rbac.TemplatesManage)).Post("/templates/{kind}/versions", s.HandleCreateTemplateVersion)
			r.With(need(rbac.TemplatesManage)).Post("/templates/{kind}/versions/{version}/activate", s.HandleActivateTemplateVersion)
			r.With(need(rbac.TemplatesView)).Get("/templates/{kind}/versions/{version}/letterhead", s.HandleTemplateLetterhead)
			r.With(need(rbac.IRView)).Get("/discipline/{id}/letter", s.HandleDisciplineLetter)
			r.With(need(rbac.EmployeesManage)).Get("/people/{ext}/certificate", s.HandleEmploymentCertificate)
			r.With(need(rbac.RecruitmentView)).Get("/recruitment/manpower", s.HandleListManpower)
			r.With(need(rbac.RecruitmentManage)).Put("/recruitment/manpower", s.HandleSaveManpower)

			r.With(need(rbac.SettingsView)).Get("/company", s.HandleGetCompany)
			r.With(need(rbac.SettingsManage)).Put("/company", s.HandleUpdateCompany)
			r.With(need(rbac.SettingsView)).Get("/leave-types", s.HandleListLeaveTypes)
			r.With(need(rbac.SettingsManage)).Post("/leave-types", s.HandleCreateLeaveType)
			r.With(need(rbac.SettingsManage)).Put("/leave-types/{id}", s.HandleUpdateLeaveType)
			r.With(need(rbac.ReportsView)).Get("/reports/{kind}", s.HandleReport)
			r.With(need(rbac.AuditView)).Get("/audit-logs", s.HandleListAuditLogs)

			r.With(need(rbac.AttendanceView)).Get("/attendance/daily", s.HandleAttendanceDaily)
			r.With(need(rbac.AttendanceView)).Get("/attendance/trend", s.HandleAttendanceTrend)
			r.With(need(rbac.AttendanceView)).Get("/attendance/employee/{ext}", s.HandleAttendanceEmployee)
			r.With(need(rbac.AttendanceManage)).Put("/attendance/records", s.HandleCorrectAttendance)
			r.With(need(rbac.AttendanceView)).Get("/holidays", s.HandleListHolidays)
			r.With(need(rbac.AttendanceView), uuidID).Get("/holidays/{id}", s.HandleGetHoliday)
			r.With(need(rbac.AttendanceManage)).Post("/holidays", s.HandleCreateHoliday)
			r.With(need(rbac.AttendanceManage)).Post("/holidays/import", s.HandleImportHolidays)
			r.With(need(rbac.AttendanceManage), uuidID).Put("/holidays/{id}", s.HandleUpdateHoliday)
			r.With(need(rbac.AttendanceManage), uuidID).Post("/holidays/{id}/deactivate", s.HandleDeactivateHoliday)
			r.With(need(rbac.AttendanceManage), uuidID).Post("/holidays/{id}/activate", s.HandleActivateHoliday)
			r.With(need(rbac.AttendanceView)).Get("/shifts", s.HandleListShifts)
			r.With(need(rbac.AttendanceManage)).Post("/shifts", s.HandleCreateShift)
			r.With(need(rbac.AttendanceManage)).Put("/shifts/{id}", s.HandleUpdateShift)
			r.With(need(rbac.AttendanceManage)).Post("/shifts/assign", s.HandleAssignShift)

			r.With(need(rbac.IRView)).Get("/discipline", s.HandleListDiscipline)
			r.With(need(rbac.IRView)).Get("/discipline/{id}", s.HandleGetDiscipline)
			r.With(need(rbac.IRManage)).Post("/discipline", s.HandleCreateDiscipline)
			r.With(need(rbac.IRManage)).Post("/discipline/{id}/revoke", s.HandleRevokeDiscipline)

			r.With(need(rbac.OffboardingView)).Get("/offboardings", s.HandleListOffboardings)
			r.With(need(rbac.OffboardingView)).Get("/offboardings/{id}", s.HandleGetOffboarding)
			r.With(need(rbac.OffboardingManage)).Post("/offboardings", s.HandleCreateOffboarding)
			r.With(need(rbac.OffboardingManage)).Post("/offboardings/{id}/tasks/{taskId}", s.HandleToggleOffboardingTask)
			r.With(need(rbac.OffboardingManage)).Post("/offboardings/{id}/complete", s.HandleCompleteOffboarding)
			r.With(need(rbac.OffboardingManage)).Post("/offboardings/{id}/cancel", s.HandleCancelOffboarding)

			r.With(need(rbac.ContractsView)).Get("/contracts", s.HandleListContracts)
			r.With(need(rbac.ContractsView)).Get("/contracts/{id}", s.HandleGetContract)
			r.With(need(rbac.ContractsManage)).Post("/contracts", s.HandleCreateContract)
			r.With(need(rbac.ContractsManage)).Post("/contracts/{id}/end", s.HandleEndContract)
			r.With(need(rbac.ContractsView)).Get("/movements", s.HandleListMovements)
			r.With(need(rbac.ContractsManage)).Post("/movements", s.HandleCreateMovement)

			r.With(need(rbac.AdminAccess)).Get("/companies", s.HandleListCompanies)
			r.With(need(rbac.RolesManage)).Post("/companies", s.HandleCreateCompany)
			r.With(need(rbac.AdminAccess)).Post("/companies/switch", s.HandleSwitchCompany)
			r.With(need(rbac.AdminAccess)).Get("/dashboard/metrics", s.HandleDashboardMetrics)
			r.With(need(rbac.ReportsView)).Post("/reports/custom", s.HandleCustomReport)
			r.With(need(rbac.ReportsView)).Get("/reports/scheduled", s.HandleListScheduledReports)
			r.With(need(rbac.ReportsExport)).Post("/reports/scheduled", s.HandleCreateScheduledReport)
			r.With(need(rbac.ReportsExport)).Post("/reports/scheduled/{id}/toggle", s.HandleToggleScheduledReport)
			r.With(need(rbac.ReportsExport)).Post("/reports/scheduled/{id}/run", s.HandleRunScheduledReport)
			r.With(need(rbac.ReportsExport)).Delete("/reports/scheduled/{id}", s.HandleDeleteScheduledReport)

			r.With(need(rbac.LeaveManage)).Get("/leave/calendar", s.HandleLeaveCalendar)
			r.With(need(rbac.LeaveManage)).Post("/leave/accrue", s.HandleLeaveAccrue)
			r.With(need(rbac.LeaveManage)).Post("/leave/joint-leave", s.HandleLeaveJointLeave)
			r.With(need(rbac.LeaveManage)).Post("/leave/expire-carryover", s.HandleLeaveCarryOverExpiry)

			r.With(need(rbac.IRView)).Get("/discipline/bipartite", s.HandleListBipartite)
			r.With(need(rbac.IRManage)).Post("/discipline/bipartite", s.HandleCreateBipartite)
			r.With(need(rbac.IRView)).Get("/discipline/bipartite/{id}/pdf", s.HandleBipartiteRisalahPDF)

			r.With(need(rbac.TaxView)).Get("/tax/pph21", s.HandleTaxMonthly)
			r.With(need(rbac.TaxExport)).Get("/tax/pph21/export", s.HandleTaxExport)
			r.With(need(rbac.TaxView)).Get("/tax/annual", s.HandleTaxAnnual)
			r.With(need(rbac.TaxView)).Get("/tax/1721-a1", s.HandleTax1721A1)
			r.With(need(rbac.TaxView)).Get("/tax/bpa1", s.HandleTaxBPA1)
			r.With(need(rbac.TaxExport)).Get("/tax/ebupot", s.HandleTaxEBupot)

			r.With(need(rbac.BPJSView)).Get("/bpjs", s.HandleBPJSReport)
			r.With(need(rbac.BPJSExport)).Get("/bpjs/export", s.HandleBPJSExport)
			r.With(need(rbac.BPJSExport)).Get("/bpjs/export-sipp", s.HandleBPJSExportSIPP)
			r.With(need(rbac.BPJSExport)).Get("/bpjs/export-edabu", s.HandleBPJSExportEDabu)

			r.With(need(rbac.RecruitmentManage)).Post("/recruitment/parse-cv", s.HandleParseCV)

			r.With(need(rbac.BonusView)).Get("/bonus-runs", s.HandleListBonusRuns)
			r.With(need(rbac.BonusView)).Get("/bonus-runs/{id}", s.HandleGetBonusRun)
			r.With(need(rbac.BonusManage)).Post("/bonus-runs", s.HandleCreateBonusRun)
			r.With(need(rbac.BonusManage)).Put("/bonus-runs/{id}/items/{itemId}", s.HandleUpdateBonusItem)
			r.With(need(rbac.BonusManage)).Post("/bonus-runs/{id}/apply", s.HandleApplyBonusRun)
			r.With(need(rbac.BonusManage)).Post("/bonus-runs/{id}/cancel", s.HandleCancelBonusRun)

			r.With(need(rbac.LoansView)).Get("/loans", s.HandleListLoans)
			r.With(uuidID, need(rbac.LoansView)).Get("/loans/{id}", s.HandleGetLoan)
			r.With(need(rbac.LoansManage)).Post("/loans", s.HandleCreateLoan)
			r.With(need(rbac.LoansView)).Post("/loans/preview", s.HandleLoanPreview)
			r.With(uuidID, need(rbac.LoansApprove)).Post("/loans/{id}/approve", s.HandleApproveLoan)
			r.With(uuidID, need(rbac.LoansApprove)).Post("/loans/{id}/reject", s.HandleRejectLoan)
			r.With(uuidID, need(rbac.LoansView)).Get("/loans/{id}/payoff", s.HandleLoanPayoffQuote)
			r.With(uuidID, need(rbac.LoansApprove)).Post("/loans/{id}/payoff", s.HandleLoanPayoff)
			r.With(uuidID, need(rbac.LoansApprove)).Post("/loans/{id}/payments", s.HandleRecordLoanPayment)
			r.With(uuidID, need(rbac.LoansApprove)).Get("/loans/{id}/payment-quote", s.HandleLoanPaymentQuote)
			r.With(uuidID, need(rbac.LoansApprove)).Post("/loans/{id}/postpone", s.HandlePostponeLoan)
			r.With(uuidID, need(rbac.LoansWaive)).Post("/loans/{id}/waive-penalty", s.HandleWaiveLoanPenalty)
			r.With(uuidID, need(rbac.LoansWaive)).Post("/loans/{id}/write-off", s.HandleWriteOffLoan)
			r.With(uuidID, need(rbac.LoansManage)).Post("/loans/{id}/close", s.HandleCloseLoan)
			r.With(need(rbac.LoansView)).Get("/loan-products", s.HandleListLoanProducts)
			r.With(need(rbac.LoansManage)).Post("/loan-products", s.HandleCreateLoanProduct)
			r.With(uuidID, need(rbac.LoansManage)).Put("/loan-products/{id}", s.HandleUpdateLoanProduct)
			r.With(uuidID, need(rbac.LoansManage)).Post("/loan-products/{id}/deactivate", s.HandleDeactivateLoanProduct)

			r.With(need(rbac.CompensationView)).Get("/components", s.HandleListComponents)
			r.With(need(rbac.CompensationManage)).Post("/components", s.HandleCreateComponent)
			r.With(need(rbac.CompensationManage)).Put("/components/{id}", s.HandleUpdateComponent)
			r.With(need(rbac.CompensationView)).Get("/people/{ext}/compensation", s.HandleListCompensation)
			r.With(need(rbac.CompensationManage)).Post("/people/{ext}/compensation", s.HandleAssignCompensation)
			r.With(need(rbac.CompensationManage)).Post("/people/{ext}/compensation/{id}/end", s.HandleEndCompensation)

			r.With(need(rbac.RolesManage)).Get("/roles", s.HandleListRoles)
			r.With(uuidID, need(rbac.RolesManage)).Put("/roles/{id}/permissions", s.HandleSetRolePermissions)
			r.With(need(rbac.RolesManage)).Post("/roles", s.HandleCreateRole)
			r.With(uuidID, need(rbac.RolesManage)).Put("/roles/{id}", s.HandleUpdateRole)
			r.With(uuidID, need(rbac.RolesManage)).Delete("/roles/{id}", s.HandleDeleteRole)
			r.With(need(rbac.RolesManage)).Put("/menus", s.HandleSetDisabledMenus)
			r.With(need(rbac.UsersManage)).Get("/users", s.HandleListUsers)
			r.With(need(rbac.UsersManage)).Put("/users/{id}", s.HandleUpdateUser)
			r.With(need(rbac.UsersManage)).Post("/users/{id}/reset-password", s.HandleResetUserPassword)
		})

		r.Route("/api/approvals", func(r chi.Router) {
			r.Use(RequirePermission(rbac.ApprovalsAll, rbac.ApprovalsTeam, rbac.ApprovalsMoney))
			r.Get("/", s.HandleListApprovals)
			r.Post("/{kind}/{id}/{decision}", s.HandleDecideRequest)
		})

		// Portal Routes (Employee Self Service)
		r.Route("/api/portal", func(r chi.Router) {
			r.Get("/payslips", s.HandlePortalMyPayslips)
			r.Get("/payslips/{id}/pdf", s.HandlePortalPayslipPDF)
			r.Get("/leave/balance", s.HandlePortalLeaveBalance)
			r.Post("/leave/attachments", s.HandleUploadLeaveAttachment)
			r.Post("/leave/requests", s.HandlePortalSubmitLeave)
			r.Get("/kpi", s.HandlePortalKpi)
			r.With(uuidID).Get("/kpi/assignments/{id}", s.HandleGetKpiAssignment)
			r.With(uuidID).Put("/kpi/assignments/{id}/self", s.HandleKpiSelfScore)
			r.With(uuidID).Put("/kpi/assignments/{id}/review", s.HandleKpiReviewScore)
			r.Get("/interviews", s.HandleMyInterviews)
			r.Get("/interviews/{id}", s.HandleMyInterview)
			r.Put("/interviews/{id}/score", s.HandleMyInterviewScore)
			r.Get("/attendance", s.HandlePortalAttendance)
			r.Get("/attendance/today", s.HandlePortalAttendanceToday)
			r.Post("/attendance/clock-{action}", s.HandlePortalClock)
			r.Get("/requests", s.HandlePortalListRequests)
			r.Post("/requests", s.HandlePortalCreateRequest)
			r.Post("/requests/{kind}/{id}/cancel", s.HandlePortalCancelRequest)
			r.Get("/loan-products", s.HandlePortalListLoanProducts)
			r.Get("/loans", s.HandlePortalListLoans)
			r.With(uuidID).Get("/loans/{id}", s.HandlePortalGetLoan)
			r.Post("/loans/preview", s.HandlePortalPreviewLoan)
			r.Post("/loans", s.HandlePortalRequestLoan)
			r.With(uuidID).Post("/loans/{id}/cancel", s.HandlePortalCancelLoan)
		})
	})

	return r
}
