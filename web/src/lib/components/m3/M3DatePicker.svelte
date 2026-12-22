<script lang="ts">
  import { tick } from 'svelte';
  import {
    Calendar as CalendarIcon,
    ChevronLeft,
    ChevronRight,
    ChevronDown,
    X,
  } from '@lucide/svelte';

  interface Props {
    value?: string; // Format: YYYY-MM-DD
    label?: string;
    id?: string;
    name?: string;
    placeholder?: string;
    required?: boolean;
    disabled?: boolean;
    min?: string; // Format: YYYY-MM-DD
    max?: string; // Format: YYYY-MM-DD
    class?: string;
    inputClass?: string;
    onchange?: (value: string) => void;
  }

  let {
    value = $bindable(''),
    label = '',
    id = '',
    name = '',
    placeholder = 'Pilih tanggal',
    required = false,
    disabled = false,
    min = '',
    max = '',
    class: className = '',
    inputClass = '',
    onchange
  }: Props = $props();

  const MONTH_NAMES = [
    'Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni',
    'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember'
  ];

  const MONTH_NAMES_SHORT = [
    'Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun',
    'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'
  ];

  const MONTH_LOOKUP: Record<string, number> = {
    jan: 1, januari: 1, january: 1,
    feb: 2, februari: 2, february: 2, peb: 2, pebruari: 2,
    mar: 3, maret: 3, march: 3,
    apr: 4, april: 4,
    mei: 5, may: 5,
    jun: 6, juni: 6, june: 6,
    jul: 7, juli: 7, july: 7,
    agu: 8, agt: 8, agustus: 8, aug: 8, august: 8,
    sep: 9, sept: 9, september: 9,
    okt: 10, oktober: 10, oct: 10, october: 10,
    nov: 11, nop: 11, november: 11, nopember: 11,
    des: 12, desember: 12, dec: 12, december: 12,
  };

  const DAY_NAMES = ['Min', 'Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab'];

  let isOpen = $state(false);
  let viewMode = $state<'calendar' | 'year'>('calendar');

  // Text input state (allows in-place typing / editing e.g. changing 2026 -> 2031)
  let inputEl = $state<HTMLInputElement | null>(null);
  let yearScrollEl = $state<HTMLDivElement | null>(null);
  let inputText = $state('');
  let inputError = $state('');
  let isFocused = $state(false);

  // Internal calendar navigation state
  let viewYear = $state(new Date().getFullYear());
  let viewMonth = $state(new Date().getMonth()); // 0-11
  let tempSelectedDate = $state<string>(''); // YYYY-MM-DD

  // Format Helper: YYYY-MM-DD to Indonesian display ("31 Des 2026")
  function formatDisplayDate(dateStr: string): string {
    if (!dateStr) return '';
    const parts = dateStr.split('-');
    if (parts.length !== 3) return dateStr;
    const y = parseInt(parts[0], 10);
    const m = parseInt(parts[1], 10) - 1;
    const d = parseInt(parts[2], 10);
    if (isNaN(y) || isNaN(m) || isNaN(d)) return dateStr;
    return `${d} ${MONTH_NAMES_SHORT[m] || ''} ${y}`;
  }

  function toValidISO(year: number, month1: number, day: number): string | null {
    if (year < 1900 || year > 2199) return null;
    if (month1 < 1 || month1 > 12) return null;
    if (day < 1 || day > 31) return null;
    const dt = new Date(year, month1 - 1, day);
    if (dt.getFullYear() !== year || dt.getMonth() !== month1 - 1 || dt.getDate() !== day) {
      return null;
    }
    return `${String(year).padStart(4, '0')}-${String(month1).padStart(2, '0')}-${String(day).padStart(2, '0')}`;
  }

  // Flexible parser: supports "31 Des 2031", "31 Desember 2031", "31/12/2031", "31-12-2031", "2031-12-31", "31122031"
  function parseFlexibleDate(raw: string): string | null {
    const trimmed = raw.trim().replace(/,/g, ' ').replace(/\s+/g, ' ');
    if (!trimmed) return null;

    // 1. ISO / Y-M-D: 2031-12-31 or 2031/12/31
    let m = /^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})$/.exec(trimmed);
    if (m) {
      return toValidISO(parseInt(m[1], 10), parseInt(m[2], 10), parseInt(m[3], 10));
    }

    // 2. D/M/Y or D-M-Y or D.M.Y: 31/12/2031
    m = /^(\d{1,2})[-/.](\d{1,2})[-/.](\d{4})$/.exec(trimmed);
    if (m) {
      return toValidISO(parseInt(m[3], 10), parseInt(m[2], 10), parseInt(m[1], 10));
    }

    // 3. Compact 8 digits: DDMMYYYY
    m = /^(\d{2})(\d{2})(\d{4})$/.exec(trimmed);
    if (m) {
      return toValidISO(parseInt(m[3], 10), parseInt(m[2], 10), parseInt(m[1], 10));
    }

    // 4. Text month: "31 Des 2031", "31 Desember 2031", "31-Des-2031"
    m = /^(\d{1,2})[\s\-/.]+([a-zA-Z]+)[\s\-/.]+(\d{4})$/.exec(trimmed);
    if (m) {
      const monthNum = MONTH_LOOKUP[m[2].toLowerCase()];
      if (!monthNum) return null;
      return toValidISO(parseInt(m[3], 10), monthNum, parseInt(m[1], 10));
    }

    return null;
  }

  function validateRange(iso: string): string {
    if (min && iso < min) return `Minimal ${formatDisplayDate(min)}`;
    if (max && iso > max) return `Maksimal ${formatDisplayDate(max)}`;
    return '';
  }

  function syncValidity(msg: string) {
    inputError = msg;
    inputEl?.setCustomValidity(msg);
  }

  // Keep visible text synced with external value changes when not actively typing
  $effect(() => {
    const ext = value;
    if (!isFocused) {
      inputText = formatDisplayDate(ext);
      if (ext) {
        const rangeErr = validateRange(ext);
        syncValidity(rangeErr);
      } else {
        syncValidity('');
      }
    }
  });

  function handleTextInput(e: Event) {
    const target = e.currentTarget as HTMLInputElement;
    inputText = target.value;
    const trimmed = inputText.trim();

    if (!trimmed) {
      syncValidity('');
      if (value !== '') {
        value = '';
        onchange?.('');
      }
      return;
    }

    const parsed = parseFlexibleDate(trimmed);
    if (parsed) {
      const rangeErr = validateRange(parsed);
      if (rangeErr) {
        syncValidity(rangeErr);
        return;
      }
      syncValidity('');
      if (parsed !== value) {
        value = parsed;
        onchange?.(parsed);
      }
    } else {
      // Clear stale validity error while user is still typing; validate strictly on blur/submit
      inputEl?.setCustomValidity('Format tanggal tidak valid (contoh: 31 Des 2031 atau 31/12/2031)');
    }
  }

  function commitTextInput() {
    const trimmed = inputText.trim();
    if (!trimmed) {
      syncValidity('');
      if (value !== '') {
        value = '';
        onchange?.('');
      }
      inputText = '';
      return;
    }

    const parsed = parseFlexibleDate(trimmed);
    if (!parsed) {
      syncValidity('Format tidak valid (cth: 31 Des 2031 / 31/12/2031)');
      return;
    }

    const rangeErr = validateRange(parsed);
    if (rangeErr) {
      syncValidity(rangeErr);
      return;
    }

    syncValidity('');
    const prev = value;
    value = parsed;
    inputText = formatDisplayDate(parsed);
    if (parsed !== prev) {
      onchange?.(parsed);
    }
  }

  function handleFocus() {
    isFocused = true;
  }

  function handleBlur() {
    isFocused = false;
    commitTextInput();
  }

  function handleInputKeydown(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      // Normalize immediately without swallowing valid form submit unless invalid
      commitTextInput();
      if (inputError) {
        e.preventDefault();
      }
    }
  }

  // Format Headline: "Rab, 11 Okt 2026"
  function formatHeadline(dateStr: string): string {
    if (!dateStr) return 'Pilih tanggal';
    const parts = dateStr.split('-');
    if (parts.length !== 3) return 'Pilih tanggal';
    const y = parseInt(parts[0], 10);
    const m = parseInt(parts[1], 10) - 1;
    const d = parseInt(parts[2], 10);
    const dateObj = new Date(y, m, d);
    if (isNaN(dateObj.getTime())) return 'Pilih tanggal';
    const dayName = DAY_NAMES[dateObj.getDay()];
    return `${dayName}, ${d} ${MONTH_NAMES_SHORT[m]} ${y}`;
  }

  function openPicker() {
    if (disabled) return;
    // Use currently typed valid date if available before opening picker
    const parsedFromInput = parseFlexibleDate(inputText);
    const seed = parsedFromInput || value || '';
    tempSelectedDate = seed;
    if (seed) {
      const parts = seed.split('-');
      if (parts.length === 3) {
        const y = parseInt(parts[0], 10);
        const m = parseInt(parts[1], 10) - 1;
        if (!isNaN(y) && !isNaN(m)) {
          viewYear = y;
          viewMonth = m;
        }
      }
    } else {
      const now = new Date();
      viewYear = now.getFullYear();
      viewMonth = now.getMonth();
    }
    viewMode = 'calendar';
    isOpen = true;
  }

  function closePicker() {
    isOpen = false;
  }

  async function toggleYearMode() {
    viewMode = viewMode === 'calendar' ? 'year' : 'calendar';
    if (viewMode === 'year') {
      await tick();
      const activeBtn = yearScrollEl?.querySelector<HTMLButtonElement>('[data-year-active="true"]');
      activeBtn?.scrollIntoView({ block: 'center' });
    }
  }

  function handleSelectDate(day: number) {
    const mStr = String(viewMonth + 1).padStart(2, '0');
    const dStr = String(day).padStart(2, '0');
    tempSelectedDate = `${viewYear}-${mStr}-${dStr}`;
  }

  function getTodayISO(): string {
    const now = new Date();
    const mStr = String(now.getMonth() + 1).padStart(2, '0');
    const dStr = String(now.getDate()).padStart(2, '0');
    return `${now.getFullYear()}-${mStr}-${dStr}`;
  }

  let isTodayAllowed = $derived.by(() => {
    const todayStr = getTodayISO();
    if (min && todayStr < min) return false;
    if (max && todayStr > max) return false;
    return true;
  });

  function handleConfirm() {
    if (required && !tempSelectedDate) return;
    const prev = value;
    value = tempSelectedDate;
    inputText = formatDisplayDate(value);
    syncValidity(value ? validateRange(value) : '');
    isOpen = false;
    if (value !== prev) {
      onchange?.(value);
    }
  }

  function handleSelectToday() {
    const now = new Date();
    viewYear = now.getFullYear();
    viewMonth = now.getMonth();
    const todayStr = getTodayISO();
    if ((!min || todayStr >= min) && (!max || todayStr <= max)) {
      tempSelectedDate = todayStr;
    }
  }

  function handleClear(e: MouseEvent) {
    e.stopPropagation();
    value = '';
    inputText = '';
    tempSelectedDate = '';
    syncValidity('');
    onchange?.('');
  }

  function prevMonth() {
    if (viewMonth === 0) {
      viewMonth = 11;
      viewYear -= 1;
    } else {
      viewMonth -= 1;
    }
  }

  function nextMonth() {
    if (viewMonth === 11) {
      viewMonth = 0;
      viewYear += 1;
    } else {
      viewMonth += 1;
    }
  }

  function selectYear(y: number) {
    viewYear = y;
    // Immediately update year of currently selected date (clamping day e.g. Feb 29 -> Feb 28)
    if (tempSelectedDate) {
      const parts = tempSelectedDate.split('-');
      if (parts.length === 3) {
        const m1 = parseInt(parts[1], 10);
        const origD = parseInt(parts[2], 10);
        const maxDay = new Date(y, m1, 0).getDate();
        const clampedD = Math.min(origD, maxDay);
        const candidate = toValidISO(y, m1, clampedD);
        if (candidate && !validateRange(candidate)) {
          tempSelectedDate = candidate;
          viewMonth = m1 - 1;
        }
      }
    }
    viewMode = 'calendar';
  }

  interface CalendarDay {
    day: number;
    isCurrentMonth: boolean;
    dateStr: string;
    isToday: boolean;
    isSelected: boolean;
    isDisabled: boolean;
  }

  let calendarDays = $derived.by<CalendarDay[]>(() => {
    const today = new Date();
    const todayStr = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}-${String(today.getDate()).padStart(2, '0')}`;

    const firstDayIndex = new Date(viewYear, viewMonth, 1).getDay();
    const daysInMonth = new Date(viewYear, viewMonth + 1, 0).getDate();
    const daysInPrevMonth = new Date(viewYear, viewMonth, 0).getDate();

    const days: CalendarDay[] = [];

    for (let i = firstDayIndex - 1; i >= 0; i--) {
      const d = daysInPrevMonth - i;
      const prevM = viewMonth === 0 ? 12 : viewMonth;
      const prevY = viewMonth === 0 ? viewYear - 1 : viewYear;
      const dateStr = `${prevY}-${String(prevM).padStart(2, '0')}-${String(d).padStart(2, '0')}`;
      days.push({
        day: d,
        isCurrentMonth: false,
        dateStr,
        isToday: dateStr === todayStr,
        isSelected: false,
        isDisabled: true
      });
    }

    for (let d = 1; d <= daysInMonth; d++) {
      const dateStr = `${viewYear}-${String(viewMonth + 1).padStart(2, '0')}-${String(d).padStart(2, '0')}`;
      const isSelected = dateStr === tempSelectedDate;
      const isToday = dateStr === todayStr;

      let isDisabled = false;
      if (min && dateStr < min) isDisabled = true;
      if (max && dateStr > max) isDisabled = true;

      days.push({
        day: d,
        isCurrentMonth: true,
        dateStr,
        isToday,
        isSelected,
        isDisabled
      });
    }

    const remaining = (7 - (days.length % 7)) % 7;
    for (let d = 1; d <= remaining; d++) {
      const nextM = viewMonth === 11 ? 1 : viewMonth + 2;
      const nextY = viewMonth === 11 ? viewYear + 1 : viewYear;
      const dateStr = `${nextY}-${String(nextM).padStart(2, '0')}-${String(d).padStart(2, '0')}`;
      days.push({
        day: d,
        isCurrentMonth: false,
        dateStr,
        isToday: dateStr === todayStr,
        isSelected: false,
        isDisabled: true
      });
    }

    return days;
  });

  const yearList = $derived.by<number[]>(() => {
    const currentYear = new Date().getFullYear();
    const startYear = Math.min(currentYear - 30, viewYear - 5);
    const endYear = Math.max(currentYear + 25, viewYear + 5);
    const list: number[] = [];
    for (let y = startYear; y <= endYear; y++) {
      list.push(y);
    }
    return list;
  });

  function handleKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && isOpen) {
      e.preventDefault();
      e.stopPropagation();
      e.stopImmediatePropagation();
      closePicker();
    }
  }

  const hasCustomHeight = $derived(/(?:^|\s)h-/.test(inputClass));
  const showClearBtn = $derived(Boolean(value && !disabled && !required));
</script>

<svelte:window onkeydowncapture={handleKeydown} />

<div class="relative flex flex-col {className}">
  {#if label}
    <label for={id || undefined} class="block font-semibold text-[#444746] dark:text-[#c4c7c5] mb-1 text-xs">
      {label}
    </label>
  {/if}

  <!-- Editable Text Input + Calendar Icon Button -->
  <div class="relative w-full">
    <input
      bind:this={inputEl}
      id={id || undefined}
      type="text"
      autocomplete="off"
      spellcheck="false"
      {disabled}
      {required}
      {placeholder}
      value={inputText}
      oninput={handleTextInput}
      onfocus={handleFocus}
      onblur={handleBlur}
      onkeydown={handleInputKeydown}
      title="Ketik manual (cth: 31 Des 2031 / 31/12/2031) atau klik ikon kalender"
      class="w-full {hasCustomHeight ? '' : 'h-9'} pl-3 {showClearBtn ? 'pr-14' : 'pr-9'} rounded-xl bg-white dark:bg-[#1e1f20] border {inputError ? 'border-rose-500 dark:border-rose-400' : 'border-[#e1e5ea] dark:border-[#353738] hover:border-[#0b57d0] dark:hover:border-[#a8c7fa] focus:border-[#0b57d0] dark:focus:border-[#a8c7fa]'} text-xs font-medium text-[#1f1f1f] dark:text-[#e3e3e3] placeholder:text-[#747775] dark:placeholder:text-[#8e918f] placeholder:font-normal transition-all duration-150 focus:outline-hidden disabled:opacity-50 disabled:cursor-not-allowed {inputClass}"
    />

    {#if showClearBtn}
      <button
        type="button"
        onclick={handleClear}
        class="absolute right-8 top-1/2 -translate-y-1/2 p-0.5 rounded-full hover:bg-[#e9eef6] dark:hover:bg-[#28292a] text-[#747775] dark:text-[#8e918f] hover:text-[#1f1f1f] dark:hover:text-white transition-colors cursor-pointer"
        title="Hapus tanggal"
        aria-label="Hapus tanggal"
      >
        <X class="w-3.5 h-3.5" />
      </button>
    {/if}

    <button
      type="button"
      {disabled}
      onclick={openPicker}
      aria-haspopup="dialog"
      aria-expanded={isOpen}
      aria-label="Buka kalender pemilih tanggal"
      title="Buka kalender"
      class="absolute right-1.5 top-1/2 -translate-y-1/2 w-6 h-6 rounded-lg flex items-center justify-center text-[#0b57d0] dark:text-[#a8c7fa] hover:bg-[#e9eef6] dark:hover:bg-[#28292a] transition-colors cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed"
    >
      <CalendarIcon class="w-4 h-4 shrink-0" />
    </button>
  </div>

  {#if inputError}
    <p class="mt-0.5 text-[10px] font-medium text-rose-600 dark:text-rose-400 leading-tight">
      {inputError}
    </p>
  {/if}

  {#if name}
    <input type="hidden" {name} {value} />
  {/if}
</div>

<!-- Material Design 3 Modal Date Picker Dialog -->
{#if isOpen}
  <div
    class="fixed inset-0 z-[70] bg-black/60 backdrop-blur-xs flex items-center justify-center p-4 animate-in fade-in duration-200"
    role="presentation"
    onclick={closePicker}
  >
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div
      role="dialog"
      aria-modal="true"
      tabindex="-1"
      aria-label="Pemilih Tanggal Material Design"
      class="w-full max-w-[340px] sm:max-w-[360px] bg-white dark:bg-[#1e1f20] rounded-[28px] shadow-2xl border border-[#e1e5ea] dark:border-[#353738] overflow-hidden flex flex-col animate-in zoom-in-95 duration-200"
      onclick={(e) => e.stopPropagation()}
    >
      <!-- Header -->
      <div class="px-6 pt-5 pb-3 border-b border-[#e1e5ea] dark:border-[#2e3032] bg-[#f8fafd] dark:bg-[#18191a]">
        <div class="text-[11px] font-bold uppercase tracking-wider text-[#747775] dark:text-[#8e918f]">
          PILIH TANGGAL
        </div>
        <div class="mt-1 flex items-center justify-between">
          <span class="text-xl sm:text-2xl font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] truncate">
            {formatHeadline(tempSelectedDate)}
          </span>
          <button
            type="button"
            onclick={toggleYearMode}
            class="p-1.5 rounded-full hover:bg-[#e9eef6] dark:hover:bg-[#28292a] text-[#0b57d0] dark:text-[#a8c7fa] transition-colors cursor-pointer"
            title="Ganti mode pemilihan tahun"
          >
            <ChevronDown class="w-4.5 h-4.5 transition-transform {viewMode === 'year' ? 'rotate-180' : ''}" />
          </button>
        </div>
      </div>

      <!-- Body -->
      <div class="p-4 flex flex-col">
        {#if viewMode === 'calendar'}
          <div class="flex items-center justify-between mb-3 px-1">
            <button
              type="button"
              onclick={toggleYearMode}
              class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold text-[#1f1f1f] dark:text-[#e3e3e3] hover:bg-[#e9eef6] dark:hover:bg-[#28292a] transition-colors cursor-pointer"
            >
              <span>{MONTH_NAMES[viewMonth]} {viewYear}</span>
              <ChevronDown class="w-3.5 h-3.5 text-[#747775] dark:text-[#8e918f]" />
            </button>

            <div class="flex items-center gap-1">
              <button
                type="button"
                onclick={prevMonth}
                class="w-8 h-8 rounded-full flex items-center justify-center text-[#444746] dark:text-[#c4c7c5] hover:bg-[#e9eef6] dark:hover:bg-[#28292a] active:bg-[#e1e5ea] transition-colors cursor-pointer"
                title="Bulan sebelumnya"
              >
                <ChevronLeft class="w-4.5 h-4.5" />
              </button>
              <button
                type="button"
                onclick={nextMonth}
                class="w-8 h-8 rounded-full flex items-center justify-center text-[#444746] dark:text-[#c4c7c5] hover:bg-[#e9eef6] dark:hover:bg-[#28292a] active:bg-[#e1e5ea] transition-colors cursor-pointer"
                title="Bulan berikutnya"
              >
                <ChevronRight class="w-4.5 h-4.5" />
              </button>
            </div>
          </div>

          <div class="grid grid-cols-7 gap-1 mb-1 text-center">
            {#each DAY_NAMES as dn, i}
              <span class="text-[11px] font-semibold {i === 0 ? 'text-red-500/80 dark:text-red-400/80' : 'text-[#747775] dark:text-[#8e918f]'}">
                {dn}
              </span>
            {/each}
          </div>

          <div class="grid grid-cols-7 gap-1 place-items-center">
            {#each calendarDays as cd}
              {#if cd.isCurrentMonth}
                <button
                  type="button"
                  disabled={cd.isDisabled}
                  onclick={() => handleSelectDate(cd.day)}
                  ondblclick={() => { handleSelectDate(cd.day); handleConfirm(); }}
                  class="w-9 h-9 sm:w-10 sm:h-10 rounded-full flex items-center justify-center text-xs sm:text-sm font-medium transition-all duration-150 cursor-pointer disabled:opacity-30 disabled:cursor-not-allowed
                    {cd.isSelected
                      ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f] font-bold shadow-sm scale-105'
                      : cd.isToday
                        ? 'border border-[#0b57d0] text-[#0b57d0] dark:border-[#a8c7fa] dark:text-[#a8c7fa] font-bold hover:bg-[#e9eef6] dark:hover:bg-[#28292a]'
                        : 'text-[#1f1f1f] dark:text-[#e3e3e3] hover:bg-[#e9eef6] dark:hover:bg-[#28292a]'
                    }"
                >
                  {cd.day}
                </button>
              {:else}
                <div class="w-9 h-9 sm:w-10 sm:h-10 flex items-center justify-center text-xs text-[#747775]/30 dark:text-[#8e918f]/30 select-none">
                  {cd.day}
                </div>
              {/if}
            {/each}
          </div>
        {:else}
          <!-- Year Selector Grid -->
          <div bind:this={yearScrollEl} class="h-64 overflow-y-auto pr-1 grid grid-cols-3 gap-2 py-2">
            {#each yearList as y}
              {@const isYearActive = y === viewYear}
              <button
                type="button"
                data-year-active={isYearActive ? 'true' : undefined}
                onclick={() => selectYear(y)}
                class="h-10 rounded-full text-xs sm:text-sm font-medium transition-all cursor-pointer flex items-center justify-center {isYearActive
                  ? 'bg-[#0b57d0] text-white dark:bg-[#a8c7fa] dark:text-[#062e6f] font-bold shadow-xs'
                  : 'text-[#1f1f1f] dark:text-[#e3e3e3] hover:bg-[#e9eef6] dark:hover:bg-[#28292a]'}"
              >
                {y}
              </button>
            {/each}
          </div>
        {/if}
      </div>

      <!-- Footer -->
      <div class="px-4 py-3 bg-[#f8fafd] dark:bg-[#18191a] border-t border-[#e1e5ea] dark:border-[#2e3032] flex items-center justify-between">
        <button
          type="button"
          disabled={!isTodayAllowed}
          onclick={handleSelectToday}
          class="px-3 py-1.5 rounded-full text-xs font-semibold text-[#0b57d0] dark:text-[#a8c7fa] hover:bg-[#e9eef6] dark:hover:bg-[#28292a] transition-colors cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed"
        >
          Hari Ini
        </button>

        <div class="flex items-center gap-2">
          <button
            type="button"
            onclick={closePicker}
            class="px-4 py-1.5 rounded-full text-xs font-medium text-[#444746] dark:text-[#c4c7c5] hover:bg-[#e9eef6] dark:hover:bg-[#28292a] transition-colors cursor-pointer"
          >
            Batal
          </button>
          <button
            type="button"
            disabled={required && !tempSelectedDate}
            onclick={handleConfirm}
            class="px-4 py-1.5 rounded-full text-xs font-semibold bg-[#0b57d0] text-white hover:bg-[#0842a0] dark:bg-[#a8c7fa] dark:text-[#062e6f] dark:hover:bg-[#8ab4f8] shadow-xs transition-colors cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed"
          >
            Pilih
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}
