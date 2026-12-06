class CreateUsers < ActiveRecord::Migration[5.2]
  def change
    create_table :users do |t|
      t.references :dealer_region, null: false, foreign_key: true
      t.string :email, null: false
      t.string :name
      t.string :api_token, null: false
      t.string :role, null: false, default: "dealer_staff"
      t.timestamps
    end
    add_index :users, :email, unique: true
    add_index :users, :api_token, unique: true
  end
end
