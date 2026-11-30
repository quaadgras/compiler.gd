#include <chrono>
#include <condition_variable>
#include <cstdio>
#include <fstream>
#include <iostream>
#include <mutex>
#include <sstream>
#include <string>
#include <thread>
#include <iomanip>
constexpr double operator""_r(long double v) { return (double)v; }
constexpr float operator""_f2(long double v) { return (float)v * 2; }
int main() {
	using namespace std::chrono;
	auto a = steady_clock::now();
	std::this_thread::sleep_for(milliseconds(20));
	auto d = steady_clock::now() - a;
	printf("%d %d\n", d >= milliseconds(19), d < seconds(5));
	printf("%ld %ld\n", (long)duration_cast<microseconds>(milliseconds(3)).count(), (long)duration_cast<seconds>(milliseconds(2999)).count());
	high_resolution_clock::time_point t = high_resolution_clock::now();
	printf("%d\n", duration_cast<nanoseconds>(high_resolution_clock::now() - t).count() >= 0);
	std::mutex m;
	std::condition_variable cv;
	bool ready = false;
	{
		std::unique_lock<std::mutex> l(m);
		printf("%d\n", cv.wait_for(l, milliseconds(10)) == std::cv_status::timeout);
		printf("%d\n", cv.wait_for(l, milliseconds(10), [&] { return ready; }));
	}
	std::thread th([&] { std::this_thread::sleep_for(milliseconds(5)); std::lock_guard<std::mutex> g(m); ready = true; cv.notify_all(); });
	{
		std::unique_lock<std::mutex> l(m);
		printf("%d\n", cv.wait_for(l, seconds(20), [&] { return ready; }));
	}
	th.join();
	printf("%g %g\n", 0.5_r, 1.5e1_f2);
	std::istringstream is;
	is.imbue(std::locale::classic());
	double v;
	is.clear(); is.str("1.25e3"); is >> v; printf("%g %d\n", v, is.fail());
	is.clear(); is.str("x"); is >> v; printf("%d\n", is.fail());
	std::istringstream w("12 ab 0x"); int n; std::string s; char c; w >> n >> s >> c; printf("%d %s %c %d\n", n, s.c_str(), c, (bool)w);
	const char *name = "/tmp/cc_fstream_test";
	{ std::ofstream o; o.open(name, std::ios::binary | std::ios::out); printf("%d\n", o.fail()); o << "line one\nx " << std::hex << std::setw(4) << std::setfill('0') << 255 << std::endl; }
	std::ifstream in(name); std::string line; while (std::getline(in, line)) printf("[%s]\n", line.c_str());
	std::ifstream none("/nonexistent/x"); printf("%d %d\n", none.is_open(), !none);
	remove(name);
}
