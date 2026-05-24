package main

// refreshOverduePersist updates overdue flags in memory and persists asynchronously when changed.
func (a *App) refreshOverduePersist(user *User) {
	a.store.mu.Lock()
	dirty := a.store.refreshOverdueForUserLocked(user)
	a.store.mu.Unlock()
	if dirty {
		a.persistStoreAsync()
	}
}
