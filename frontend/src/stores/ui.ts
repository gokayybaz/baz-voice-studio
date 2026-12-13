import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";

/** İstemci arayüz durumu (sunucu verisi burada tutulmaz). */
interface UiState {
  /** Masaüstü kenar çubuğu daraltılmış mı (kalıcı). */
  sidebarCollapsed: boolean;
  /** Mobil gezinme çekmecesi açık mı. */
  mobileNavOpen: boolean;
  /** Sağ panel (inspector) açık mı. */
  inspectorOpen: boolean;
  /** Sayfada sağ panel içeriği var mı: yoksa aç/kapat düğmesi gösterilmez. */
  inspectorMounted: number;
  toggleSidebar: () => void;
  setMobileNavOpen: (open: boolean) => void;
  setInspectorOpen: (open: boolean) => void;
  registerInspector: () => () => void;
}

export const useUiStore = create<UiState>()(
  persist(
    (set) => ({
      sidebarCollapsed: false,
      mobileNavOpen: false,
      inspectorOpen: false,
      inspectorMounted: 0,
      toggleSidebar: () => set((s) => ({ sidebarCollapsed: !s.sidebarCollapsed })),
      setMobileNavOpen: (open) => set({ mobileNavOpen: open }),
      setInspectorOpen: (open) => set({ inspectorOpen: open }),
      registerInspector: () => {
        set((s) => ({ inspectorMounted: s.inspectorMounted + 1 }));
        return () =>
          set((s) => {
            const inspectorMounted = Math.max(0, s.inspectorMounted - 1);
            return { inspectorMounted, inspectorOpen: inspectorMounted > 0 && s.inspectorOpen };
          });
      },
    }),
    {
      name: "baz-ui",
      storage: createJSONStorage(() => localStorage),
      // Yalnızca tercih kalıcıdır; açık çekmece/panel gibi anlık durumlar değil.
      partialize: (s) => ({ sidebarCollapsed: s.sidebarCollapsed }),
      // Sunucu çıktısıyla eşleşsin diye depodan okuma istemcide, mount sonrası yapılır.
      skipHydration: true,
    },
  ),
);
