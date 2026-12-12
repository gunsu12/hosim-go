// Barrel export for Accounting Domain Pages
// Organized to match internal/accounting/<subdomain>

export { default as ChartOfAccountsPage } from './coa/IndexPage.svelte';
export {
  FiscalPeriodsPage,
  FiscalYearsPage
} from './fiscalperiod';
export { JournalsPage } from './journal';
export { LedgerPage } from './ledger';
export { ReportsPage } from './report';
