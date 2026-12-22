<script lang="ts">
  import { Sparkles } from '@lucide/svelte';
  import { auth } from '$lib/stores/auth.svelte';
  import M3Button from '$lib/components/m3/M3Button.svelte';
  import M3Modal from '$lib/components/m3/M3Modal.svelte';
  import type { LowStockSuggestionRecord } from '$lib/types/procurement';
  import type { ItemSummaryRecord } from '$lib/types/master/item';

  interface Props {
    isOpen: boolean;
    suggestions: LowStockSuggestionRecord[];
    loading?: boolean;
    storageMap: Map<string, string>;
    itemMap: Map<string, ItemSummaryRecord>;
    onImport: () => void | Promise<void>;
    onClose: () => void;
  }

  let {
    isOpen,
    suggestions,
    loading = false,
    storageMap,
    itemMap,
    onImport,
    onClose
  }: Props = $props();
</script>

<M3Modal
  {isOpen}
  title="Saran Pengadaan dari Stok Menipis"
  size="3xl"
  icon={Sparkles}
  {onClose}
>
  {#if loading}
    <p class="text-xs text-[#747775] py-6 text-center">
      Membaca saldo stok menipis dari inventory...
    </p>
  {:else if suggestions.length === 0}
    <p class="text-xs text-[#747775] py-6 text-center">
      Semua item berada di atas batas min_stock.
    </p>
  {:else}
    <div
      class="overflow-auto max-h-80 rounded-xl border border-[#e1e5ea] dark:border-[#353738]"
    >
      <table class="w-full text-xs text-left border-collapse">
        <thead class="bg-[#f8fafd] dark:bg-[#28292a] border-b border-[#e1e5ea]">
          <tr>
            <th class="px-3 py-2">Gudang</th>
            <th class="px-3 py-2">Item</th>
            <th class="px-3 py-2 text-right">Tersedia</th>
            <th class="px-3 py-2 text-right">Min Stock</th>
            <th class="px-3 py-2 text-right">Saran Order</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-[#e1e5ea]/60">
          {#each suggestions as s (s.storage_id + s.item_id)}
            <tr>
              <td class="px-3 py-2">
                {storageMap.get(s.storage_id) || s.storage_id}
              </td>
              <td class="px-3 py-2">
                {itemMap.get(s.item_id)?.name || s.item_id}
              </td>
              <td class="px-3 py-2 text-right font-mono">
                {Number(s.available_quantity)}
              </td>
              <td class="px-3 py-2 text-right font-mono">
                {Number(s.min_stock)}
              </td>
              <td class="px-3 py-2 text-right font-mono font-bold text-[#0b57d0]">
                {Number(s.suggested_qty)}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  {#snippet footer()}
    <M3Button variant="text" onclick={onClose}>Tutup</M3Button>
    {#if suggestions.length > 0 && auth.hasPermission('procurement:requisition:create')}
      <M3Button onclick={onImport}>Buat Draf PR dari Saran Ini</M3Button>
    {/if}
  {/snippet}
</M3Modal>
