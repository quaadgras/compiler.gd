// std::mutex, std::recursive_mutex and std::condition_variable, which are
// Go's sync.Mutex and internal/c23's own (cxxsync.go), from threads.
#include <stdio.h>
#include <mutex>
#include <condition_variable>
#include <thread>

static std::mutex mu;
static std::recursive_mutex rmu;
static long counter, rcounter;

static void nested(int depth) {
	std::lock_guard<std::recursive_mutex> g(rmu);
	rcounter++;
	if (depth > 0)
		nested(depth - 1);
}

struct Queue {
	std::mutex m;
	std::condition_variable cv;
	int items[64];
	int n = 0, taken = 0;
	bool done = false;
};

int main() {
	std::thread ts[4];
	for (auto &t : ts)
		t = std::thread([] {
			for (int i = 0; i < 10000; i++) {
				std::lock_guard<std::mutex> g(mu);
				counter++;
			}
			for (int i = 0; i < 1000; i++)
				nested(3);
		});
	for (auto &t : ts)
		t.join();
	printf("counter %ld, recursive %ld\n", counter, rcounter);

	printf("try_lock: %d", mu.try_lock());
	printf(" again: %d\n", mu.try_lock());
	mu.unlock();
	rmu.lock();
	printf("recursive try_lock: %d\n", rmu.try_lock());
	rmu.unlock();
	rmu.unlock();

	Queue *q = new Queue;
	long sum = 0;
	std::thread consumer([&] {
		std::unique_lock<std::mutex> l(q->m);
		for (;;) {
			q->cv.wait(l, [&] { return q->taken < q->n || q->done; });
			if (q->taken == q->n && q->done)
				break;
			sum += q->items[q->taken++ % 64];
			q->cv.notify_all();
		}
	});
	for (int i = 1; i <= 1000; i++) {
		std::unique_lock<std::mutex> l(q->m);
		q->cv.wait(l, [&] { return q->n - q->taken < 64; });
		q->items[q->n++ % 64] = i;
		q->cv.notify_one();
	}
	{
		std::lock_guard<std::mutex> g(q->m);
		q->done = true;
	}
	q->cv.notify_all();
	consumer.join();
	printf("sum %ld\n", sum);
	delete q;
}
