import { initializeApp, getApps, type FirebaseApp } from 'firebase/app'
import {
  getAuth,
  createUserWithEmailAndPassword,
  signInWithEmailAndPassword,
  sendEmailVerification,
  sendPasswordResetEmail,
  signOut as fbSignOut,
  onAuthStateChanged,
  type Auth,
  type User as FirebaseUser,
} from 'firebase/auth'
import type { FirebaseClientConfig } from './types'

let app: FirebaseApp | null = null
let authInst: Auth | null = null

export function initFirebaseAuth(cfg: FirebaseClientConfig): Auth {
  if (authInst) return authInst
  if (!cfg.apiKey || !cfg.projectId) {
    throw new Error('Firebase authentication is not configured on this server.')
  }
  app = getApps().length > 0 ? getApps()[0] : initializeApp(cfg)
  authInst = getAuth(app)
  return authInst
}

export function subscribeAuth(auth: Auth, cb: (user: FirebaseUser | null) => void): () => void {
  return onAuthStateChanged(auth, cb)
}

export async function firebaseSignIn(auth: Auth, email: string, password: string): Promise<FirebaseUser> {
  const cred = await signInWithEmailAndPassword(auth, email, password)
  return cred.user
}

export async function firebaseSignUp(auth: Auth, email: string, password: string): Promise<FirebaseUser> {
  const cred = await createUserWithEmailAndPassword(auth, email, password)
  await sendEmailVerification(cred.user)
  return cred.user
}

export async function firebaseResendVerification(user: FirebaseUser): Promise<void> {
  await sendEmailVerification(user)
}

export async function firebaseReloadUser(user: FirebaseUser): Promise<FirebaseUser> {
  await user.reload()
  return user
}

export async function firebaseResetPassword(auth: Auth, email: string): Promise<void> {
  await sendPasswordResetEmail(auth, email)
}

export async function firebaseSignOut(auth: Auth): Promise<void> {
  await fbSignOut(auth)
}
