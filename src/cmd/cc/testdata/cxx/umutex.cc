#include <atomic>
#include <cstdio>
#include <mutex>
#include <new>
struct UMutex {
	constexpr UMutex() {}
	~UMutex() = default;
	void lock() { std::mutex *m = fMutex.load(); if (!m) m = get(); m->lock(); }
	void unlock() { fMutex.load()->unlock(); }
	std::mutex *get() { std::mutex *m = new (fStorage) std::mutex(); fMutex.store(m); fListLink = head; head = this; return m; }
	alignas(std::mutex) char fStorage[sizeof(std::mutex)] {};
	std::atomic<std::mutex *> fMutex { nullptr };
	UMutex *fListLink { nullptr };
	static UMutex *head;
};
UMutex *UMutex::head;
namespace { UMutex cp; UMutex two[2]; }
static UMutex other;
int main() {
	cp.lock(); other.lock(); two[1].lock();
	cp.unlock(); other.unlock(); two[1].unlock();
	{ std::lock_guard<UMutex> g(cp); }
	int n = 0;
	for (UMutex *m = UMutex::head; m; m = m->fListLink) n++;
	UMutex l; l.lock(); l.unlock(); UMutex::head = l.fListLink;
	UMutex *h = (UMutex *)::operator new(sizeof(UMutex)); new (h) UMutex(); h->lock(); h->unlock();
	printf("%d\n", n);
}
