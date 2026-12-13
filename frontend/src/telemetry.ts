export type PageCategory = 'library' | 'editor' | 'shared' | 'insights' | 'profile'
export function pageCategory(): PageCategory {
  if (location.pathname.startsWith('/shared/')) return 'shared'
  if (location.pathname.startsWith('/notes/')) return 'editor'
  if (location.pathname.startsWith('/insights')) return 'insights'
  return 'library'
}
// Observer: product actions are independent from storage, cookies and analytics consent.
export function productAction(name: string, page = pageCategory()) {
  window.dispatchEvent(new CustomEvent('product-action', { detail: { name, page } }))
}
