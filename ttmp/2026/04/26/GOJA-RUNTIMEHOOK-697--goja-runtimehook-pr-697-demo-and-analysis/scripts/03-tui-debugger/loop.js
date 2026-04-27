function sumRange(n) {
    var total = 0;
    for (var i = 1; i <= n; i++) {
        total = total + i;
    }
    return total;
}

var result = sumRange(5);
