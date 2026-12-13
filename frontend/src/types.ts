export interface User {
  id: string
  login: string
  displayName: string
  createdAt: string
  updatedAt: string
}
export interface Note {
  id: string
  ownerUserId: string
  title: string
  markdown: string
  revision: number
  role: 'OWNER' | 'EDITOR' | 'READER'
  updatedByUserId: string
  createdAt: string
  updatedAt: string
  expiredAt: string
}
export interface Version {
  id: string
  number: number
  revision: number
  title: string
  markdown: string
  source: string
  createdByUserId: string
  authorName: string
  createdAt: string
}
export interface Editor {
  userId: string
  login: string
  displayName: string
}
export interface Share {
  id: string
  type: 'READ' | 'WRITE'
  expiresAt: string
}
