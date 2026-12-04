function greet(name) {
    return "halo, " + name;
}

let names = ["rei", "hana"];
for i in 0..1 {
    print(greet(names[i]));
}
