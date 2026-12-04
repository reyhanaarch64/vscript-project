import std from "std:io";

function factorial(n) {
    if n <= 1 {
        return 1;
    }
    return n * factorial(n - 1);
}

std.io.print(factorial(6));
