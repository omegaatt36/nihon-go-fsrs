export interface BrowseReturn { href: string; scroll: number }
interface NavigationState { scroll: number; browseReturn?: BrowseReturn; aboutFromLogin?: boolean }

export function navigationState(state: unknown): NavigationState {
  const data = (state as { nihongo?: Partial<NavigationState> } | null)?.nihongo;
  const origin = data?.browseReturn;
  return {
    scroll: typeof data?.scroll === 'number' && Number.isFinite(data.scroll) ? Math.max(0, data.scroll) : 0,
    browseReturn: origin && /^\/ui\/(?:browse|reading)(?:\?|$)/.test(origin.href) && Number.isFinite(origin.scroll)
      ? { href: origin.href, scroll: Math.max(0, origin.scroll) } : undefined,
    aboutFromLogin: data?.aboutFromLogin === true,
  };
}

export function withNavigationState(state: unknown, navigation: NavigationState): Record<string, unknown> {
  return { ...(state && typeof state === 'object' ? state : {}), nihongo: navigation };
}
