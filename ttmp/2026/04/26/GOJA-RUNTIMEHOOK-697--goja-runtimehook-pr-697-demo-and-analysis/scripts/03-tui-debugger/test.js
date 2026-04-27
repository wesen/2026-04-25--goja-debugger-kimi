function fib(n) {
  if (n <= 1) return 1;
  return fib(n - 1) + fib(n - 2);
}
var r = fib(5);
console.log(r)
